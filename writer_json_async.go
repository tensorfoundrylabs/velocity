package velocity

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
)

// AsyncPolicy selects what a logging goroutine does when the asynchronous
// structured queue is full.
type AsyncPolicy int

const (
	// AsyncBlock back-pressures the caller until the drainer makes room.
	// Lossless: the queue can slow logging down but never silently lose
	// records. The zero value, so AsyncConfig{} is the conservative default.
	AsyncBlock AsyncPolicy = iota
	// AsyncDrop discards the formatted record, returns immediately, and
	// counts the loss in DroppedCount. Use for paths where logging must never
	// stall the request (the reason async output exists) and an occasional
	// dropped line under sustained sink stalls is acceptable.
	AsyncDrop
)

// DefaultAsyncQueue is the queue depth used when AsyncConfig.Queue is unset.
//
// 8192 records absorb roughly 130-400ms of burst at tens of thousands of
// lines per second (at 60k lines/s — two INFO lines per request at 30k req/s —
// it is ~140ms of headroom), which rides out scheduler spikes and short page
// cache flushes without the caller noticing. Buffers come from sync.Pool and
// return to it after the drainer writes, so the queue holds no buffer memory
// of its own: the one-off cost is the first Queue records allocating one 2KiB
// buffer per slot (16 MiB at the default depth) while the pool warms, after
// which the pool serves steady state and the collector can reclaim idle
// buffers between GC cycles. Records larger than the 32KiB pool-eligibility
// cap are not pooled, so while one waits in the queue it occupies a slot at
// full size: the worst case scales with the largest records still queued,
// not with the pool cap. Close drains every queued record, so its worst case
// is Queue sink writes with no library-side timeout; a deadline-bounded
// caller must bound Close itself.
const DefaultAsyncQueue = 8192

// AsyncConfig configures the opt-in asynchronous structured output. Supply it
// through WithAsyncOutput; without that option the JSON writer stays fully
// synchronous and byte-for-byte identical to previous behaviour.
type AsyncConfig struct {
	// Batch optionally combines queued records into fewer sink writes. The
	// zero value writes every record on its own.
	Batch AsyncBatchConfig

	// Queue is the bounded queue depth between logging goroutines and the
	// single drainer. Non-positive values select DefaultAsyncQueue.
	Queue int

	// OnFull selects block or drop behaviour when the queue is full.
	OnFull AsyncPolicy
}

// Batching defaults and ceilings.
const (
	// defaultAsyncBatchRecords is the batch record bound when
	// AsyncBatchConfig.MaxRecords is unset on an enabled batch.
	defaultAsyncBatchRecords = 64
	// defaultAsyncBatchBytes is the batch byte bound when
	// AsyncBatchConfig.MaxBytes is unset on an enabled batch (32 KiB).
	defaultAsyncBatchBytes = bufXLargeSize

	// MaxAsyncBatchBytes caps AsyncBatchConfig.MaxBytes. The drainer
	// allocates one buffer of this size, so the cap bounds that allocation
	// (and the memory a misconfiguration can pin) rather than relying on
	// make panicking for absurd values. 1 MiB matches the largest logger
	// buffer the config accepts, and a sink write that large already
	// amortises syscall cost, so a bigger batch buys nothing.
	MaxAsyncBatchBytes = 1 << 20
	// MaxAsyncBatchRecords caps AsyncBatchConfig.MaxRecords. 4096 records is
	// already 64 times the default; beyond it a batch is byte-bound for
	// realistic records. A batch may exceed the queue depth, because the
	// drainer keeps taking records the producers enqueue while it gathers.
	MaxAsyncBatchRecords = 4096
)

// AsyncBatchConfig bounds how many queued JSON records and bytes can share a
// write to the sink. The drainer writes the current batch as soon as the queue
// empties, so batching never adds latency. The sink must accept multiple
// newline-delimited JSON records in one Write call. Records larger than
// MaxBytes are written individually.
//
// The zero value disables batching. Setting either field enables it, and the
// other falls back to its default. MaxRecords of 1 also disables batching.
// Negative values and values above MaxAsyncBatchRecords or MaxAsyncBatchBytes
// are rejected by TryNew (and so panic in New); NewAsyncJSONWriter, which cannot return an
// error, clamps them instead.
type AsyncBatchConfig struct {
	// MaxRecords defaults to 64 records when zero.
	MaxRecords int
	// MaxBytes defaults to 32 KiB when zero. The drainer
	// allocates one buffer of this size when it first combines records.
	MaxBytes int
}

// validate reports every out-of-range field.
func (b AsyncBatchConfig) validate() error {
	var errs []error
	if b.MaxRecords < 0 || b.MaxRecords > MaxAsyncBatchRecords {
		errs = append(errs, fmt.Errorf("async batch MaxRecords must be between 0 and %d, got %d",
			MaxAsyncBatchRecords, b.MaxRecords))
	}
	if b.MaxBytes < 0 || b.MaxBytes > MaxAsyncBatchBytes {
		errs = append(errs, fmt.Errorf("async batch MaxBytes must be between 0 and %d, got %d",
			MaxAsyncBatchBytes, b.MaxBytes))
	}
	return errors.Join(errs...)
}

// resolve returns the effective bounds and whether batching is on, clamping
// anything validate would reject so a direct constructor cannot panic the
// drainer.
func (b AsyncBatchConfig) resolve() (AsyncBatchConfig, bool) {
	// Negatives are invalid, not "set": treat them as unset before deciding
	// whether batching is on, so all-non-positive means off.
	b.MaxRecords = max(b.MaxRecords, 0)
	b.MaxBytes = max(b.MaxBytes, 0)
	if b.MaxRecords == 0 && b.MaxBytes == 0 || b.MaxRecords == 1 {
		return AsyncBatchConfig{}, false
	}
	if b.MaxRecords == 0 {
		b.MaxRecords = defaultAsyncBatchRecords
	}
	if b.MaxBytes == 0 {
		b.MaxBytes = defaultAsyncBatchBytes
	}
	b.MaxRecords = min(b.MaxRecords, MaxAsyncBatchRecords)
	b.MaxBytes = min(b.MaxBytes, MaxAsyncBatchBytes)
	return b, true
}

// jsonAsyncItem is one slot in the drainer's queue: a formatted record, an
// optional barrier to acknowledge once everything ahead of it is written, and
// the stop flag that retires the drainer during Close.
type jsonAsyncItem struct {
	buf     *bytes.Buffer // nil on barrier-only and stop items
	barrier chan struct{} // closed after the item (and all before it) is written
	stop    bool          // drainer exit sentinel; only sent by Close
}

// jsonAsync is the async state of a JSONWriter. Constructed once, before the
// writer is published to its readers.
type jsonAsync struct {
	// The drainer records its first failure; Close reads it after done closes.
	writeErr error
	ch       chan jsonAsyncItem

	// done closes when the drainer exits, so Close can prove no write is in
	// progress before flushing the underlying sink.
	done chan struct{}

	policy  AsyncPolicy
	dropped atomic.Uint64

	// writeMu serialises the drainer's writes (and Flush's underlying flush)
	// and is NEVER held across admission: w.mu stays a short admission lock
	// in async mode so callers cannot queue behind a syscall, which is the
	// contention this whole file exists to remove.
	writeMu sync.Mutex
}

// NewAsyncJSONWriter builds a JSONWriter whose records are formatted on the
// caller's goroutine exactly as in the synchronous writer, then handed to a
// single background drainer that performs the write. No syscall — and no
// mutex held across one — ever runs on the logging goroutine. cfg.Batch, when
// set, lets the drainer combine queued records; out-of-range batch bounds are
// clamped here because the constructor cannot return an error.
func NewAsyncJSONWriter(out io.Writer, cfg AsyncConfig) *JSONWriter {
	w := NewJSONWriter(out)
	w.startAsync(cfg)
	return w
}

func (w *JSONWriter) startAsync(cfg AsyncConfig) {
	depth := cfg.Queue
	if depth <= 0 {
		depth = DefaultAsyncQueue
	}
	w.async = &jsonAsync{
		ch:     make(chan jsonAsyncItem, depth),
		policy: cfg.OnFull,
		done:   make(chan struct{}),
	}
	if batch, ok := cfg.Batch.resolve(); ok {
		go w.drainBatchedAsync(batch)
		return
	}
	go w.drainAsync()
}

// enqueueAsync hands a completed buffer to the drainer. Reliable records
// (Fatal, and Flush's drain barrier) are never dropped and block until the
// drainer has written everything accepted before them, preserving ordering
// with earlier async entries.
func (w *JSONWriter) enqueueAsync(rawBuf *bytes.Buffer, reliable bool) {
	a := w.async
	if reliable {
		b := make(chan struct{})
		a.ch <- jsonAsyncItem{buf: rawBuf, barrier: b}
		<-b
		return
	}
	if a.policy == AsyncDrop {
		select {
		case a.ch <- jsonAsyncItem{buf: rawBuf}:
			return
		default:
			a.dropped.Add(1)
			w.putJSONBuffer(rawBuf)
			return
		}
	}
	a.ch <- jsonAsyncItem{buf: rawBuf}
}

// drainAsync owns the underlying writes for the async lifetime. It exits
// only on the Close sentinel, by which point
// admission has stopped and every admitted enqueue has landed.
func (w *JSONWriter) drainAsync() {
	a := w.async
	defer close(a.done)
	for {
		item := <-a.ch
		if item.buf != nil {
			w.writeAsyncOutput(item.buf.Bytes(), 1)
			w.putJSONBuffer(item.buf)
		}
		if item.barrier != nil {
			close(item.barrier)
		}
		if item.stop {
			return
		}
	}
}

func (w *JSONWriter) drainBatchedAsync(cfg AsyncBatchConfig) {
	a := w.async
	defer close(a.done)
	var batch []byte
	item := <-a.ch
	for {
		if item.buf != nil && item.barrier == nil {
			first := item.buf
			// A record at or over MaxBytes gathers nothing and is written alone.
			// A barrier or a record that would overflow the batch stays in
			// item and is processed only after the existing bytes are written.
			var records int
			batch, item, records = w.gatherAsyncBatch(first, batch[:0], cfg)
			if len(batch) == 0 {
				w.writeAsyncOutput(first.Bytes(), 1)
			} else {
				w.writeAsyncOutput(batch, records)
			}
			w.putJSONBuffer(first)
			if item != (jsonAsyncItem{}) {
				continue
			}
		} else {
			if item.buf != nil {
				w.writeAsyncOutput(item.buf.Bytes(), 1)
				w.putJSONBuffer(item.buf)
			}
			if item.barrier != nil {
				close(item.barrier)
			}
			if item.stop {
				return
			}
		}
		item = <-a.ch
	}
}

// gatherAsyncBatch appends queued records to batch until a bound, a barrier
// or an empty queue stops it. It returns the combined bytes (empty when only
// first was taken), the item that stopped it and how many records the batch
// holds, so a failed write can report exactly how many were lost.
func (w *JSONWriter) gatherAsyncBatch(first *bytes.Buffer, batch []byte, cfg AsyncBatchConfig) ([]byte, jsonAsyncItem, int) {
	size := first.Len()
	records := 1
	for ; records < cfg.MaxRecords && size < cfg.MaxBytes; records++ {
		select {
		case next := <-w.async.ch:
			if next.buf == nil || next.barrier != nil || next.buf.Len() > cfg.MaxBytes-size {
				return batch, next, records
			}
			if len(batch) == 0 {
				if batch == nil {
					batch = make([]byte, 0, cfg.MaxBytes)
				}
				batch = append(batch, first.Bytes()...)
			}
			batch = append(batch, next.buf.Bytes()...)
			size = len(batch)
			w.putJSONBuffer(next.buf)
		default:
			return batch, jsonAsyncItem{}, records
		}
	}
	return batch, jsonAsyncItem{}, records
}

// writeAsyncOutput writes p, which holds the given number of records, and
// remembers the first failure for Close.
func (w *JSONWriter) writeAsyncOutput(p []byte, records int) {
	a := w.async
	a.writeMu.Lock()
	err := w.writeOutput(p, records)
	a.writeMu.Unlock()
	if err != nil && a.writeErr == nil {
		a.writeErr = fmt.Errorf("json write failed: %w", err)
	}
}

// DroppedCount reports how many records AsyncDrop has discarded. It is always
// 0 on a synchronous writer, mirroring MultiWriter.DroppedCount.
func (w *JSONWriter) DroppedCount() uint64 {
	if a := w.async; a != nil {
		return a.dropped.Load()
	}
	return 0
}
