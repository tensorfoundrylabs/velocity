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
// cache flushes without the caller noticing.
//
// Memory: a queued record keeps its buffer until the drainer has written it, so
// a full queue holds Queue buffers at once. A record of up to 2 KiB occupies a
// 2 KiB buffer: if it was formatted in a larger pooled buffer (one that once
// carried a big record), it is copied into a 2 KiB one before queueing and the
// large buffer goes straight back to the pool. That makes the common case
// Queue x 2 KiB (16 MiB at the default depth), reached once while the pools
// warm; idle buffers are reclaimable between GC cycles. A record over 2 KiB is
// not compacted and holds the capacity of the buffer it was formatted in.
// Queue x 32 KiB (256 MiB at the default depth) bounds only a queue holding
// nothing but pool-eligible buffers. The 32 KiB pool cap applies when a buffer
// is returned to the pool after delivery, not when it is queued, so a record
// larger than 32 KiB waits at its own size and the queue can hold the sum of
// the capacities of every record in it, with no bound from the depth alone.
// That capacity can exceed the record's length: a record over 32 KiB is not
// copied down, so a padded json.Marshaler value that json.Compact shrinks
// leaves its whole grown array in the slot until delivery.
// Close drains every queued record, so its worst case is Queue
// sink writes with no library-side timeout; a deadline-bounded caller must
// bound Close itself.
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
	compact bool          // buf came from the compact pool, not the formatting pool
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

	// compactPool holds the 2 KiB buffers small records are copied into so
	// they do not pin the large buffer they were formatted in while queued.
	compactPool sync.Pool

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
	w.async.compactPool.New = func() any { return bytes.NewBuffer(make([]byte, 0, bufMediumSize)) }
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
		// Compacted like any other record: each concurrent Fatal parks a queue
		// slot, so a burst of them would otherwise pin a 32 KiB buffer apiece
		// for a few hundred bytes. The barrier rides on the compacted item, so
		// the ordering and acknowledgement are unchanged, and the drainer
		// returns the buffer to whichever pool it came from.
		item := w.compactForQueue(rawBuf)
		item.barrier = make(chan struct{})
		a.ch <- item
		<-item.barrier
		return
	}
	item := w.compactForQueue(rawBuf)
	if a.policy == AsyncDrop {
		select {
		case a.ch <- item:
			return
		default:
			a.dropped.Add(1)
			w.putAsyncBuffer(item)
			return
		}
	}
	a.ch <- item
}

// compactForQueue wraps a finished record for the queue. A record that fits
// in bufMediumSize but was formatted in a buffer larger than that is
// copied into a right-sized compact buffer and the large one returns to the
// formatting pool at once, so a queue full of small records does not pin the
// capacity of the largest records the pool has ever carried. Larger records
// are queued as they are. The copy is at most bufMediumSize bytes, and only
// happens for such larger buffers.
func (w *JSONWriter) compactForQueue(rawBuf *bytes.Buffer) jsonAsyncItem {
	if rawBuf.Cap() <= bufMediumSize || rawBuf.Len() > bufMediumSize {
		return jsonAsyncItem{buf: rawBuf}
	}
	c, _ := w.async.compactPool.Get().(*bytes.Buffer)
	if c == nil {
		c = bytes.NewBuffer(make([]byte, 0, bufMediumSize))
	}
	c.Reset()
	c.Write(rawBuf.Bytes())
	w.putJSONBuffer(rawBuf)
	return jsonAsyncItem{buf: c, compact: true}
}

// putAsyncBuffer returns a queued item's buffer to the pool it came from.
func (w *JSONWriter) putAsyncBuffer(item jsonAsyncItem) {
	if !item.compact {
		w.putJSONBuffer(item.buf)
		return
	}
	if item.buf.Cap() <= 2*bufMediumSize {
		w.async.compactPool.Put(item.buf)
	}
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
			w.putAsyncBuffer(item)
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
			first := item
			// A record at or over MaxBytes gathers nothing and is written alone.
			// A barrier or a record that would overflow the batch stays in
			// item and is processed only after the existing bytes are written.
			var records int
			batch, item, records = w.gatherAsyncBatch(first, batch[:0], cfg)
			if len(batch) == 0 {
				w.writeAsyncOutput(first.buf.Bytes(), 1)
			} else {
				w.writeAsyncOutput(batch, records)
			}
			w.putAsyncBuffer(first)
			if item != (jsonAsyncItem{}) {
				continue
			}
		} else {
			if item.buf != nil {
				w.writeAsyncOutput(item.buf.Bytes(), 1)
				w.putAsyncBuffer(item)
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
func (w *JSONWriter) gatherAsyncBatch(first jsonAsyncItem, batch []byte, cfg AsyncBatchConfig) ([]byte, jsonAsyncItem, int) {
	size := first.buf.Len()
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
				batch = append(batch, first.buf.Bytes()...)
			}
			batch = append(batch, next.buf.Bytes()...)
			size = len(batch)
			w.putAsyncBuffer(next)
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
