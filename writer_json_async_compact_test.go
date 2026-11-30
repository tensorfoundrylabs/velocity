package velocity

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

// oversizedRecord returns a buffer holding line but with the capacity of a
// pooled buffer that once carried a large record, which is what pins memory
// while a small record waits in the queue.
func oversizedRecord(line string) *bytes.Buffer {
	b := bytes.NewBuffer(make([]byte, 0, bufXLargeSize))
	b.WriteString(line)
	b.WriteByte('\n')
	return b
}

func asyncCompactModes() map[string]AsyncConfig {
	return map[string]AsyncConfig{
		"plain":   {Queue: 512, OnFull: AsyncDrop},
		"batched": {Queue: 512, OnFull: AsyncDrop, Batch: AsyncBatchConfig{MaxRecords: 2}},
	}
}

// A saturated queue of small records formatted in oversized buffers, with a few
// genuinely large records mixed in, must not hold the oversized capacity: each
// small record is compacted to the 2 KiB class on the way in, in plain and
// batching mode alike.
func TestAsyncQueue_SmallRecordsDoNotPinLargeBuffers(t *testing.T) {
	t.Parallel()
	for name, cfg := range asyncCompactModes() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sink := &asyncTestWriter{release: make(chan struct{})}
			w := NewAsyncJSONWriter(sink, cfg)

			// Park the drainer inside the stalled sink so the queue stays as filled.
			w.enqueueAsync(oversizedRecord(`{"warm":1}`), false)
			waitFor(t, func() bool { return len(w.async.ch) == 0 }, 5*time.Second, time.Millisecond, "drainer takes the first record")

			const small, large = 300, 10
			big := strings.Repeat("x", 20<<10)
			for i := range small {
				w.enqueueAsync(oversizedRecord(fmt.Sprintf(`{"i":%d}`, i)), false)
			}
			for range large {
				w.enqueueAsync(oversizedRecord(`{"big":"`+big+`"}`), false)
			}

			var smallItems, smallCap, largeItems int
			for len(w.async.ch) > 0 {
				it := <-w.async.ch
				if it.buf == nil {
					continue
				}
				if it.buf.Len() > bufMediumSize {
					largeItems++
					continue
				}
				smallItems++
				smallCap += it.buf.Cap()
				if it.buf.Cap() > 2*bufMediumSize {
					t.Fatalf("queued %d-byte record holds a %d-byte buffer", it.buf.Len(), it.buf.Cap())
				}
			}
			if smallItems < small-4 || largeItems != large {
				t.Fatalf("queue held %d small and %d large records, want about %d and %d", smallItems, largeItems, small, large)
			}
			// The uncompacted cost would be smallItems x 32 KiB.
			if limit := smallItems * 2 * bufMediumSize; smallCap > limit {
				t.Errorf("small records hold %d bytes of capacity, limit %d", smallCap, limit)
			}

			close(sink.release)
			if err := w.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}
		})
	}
}

// Compaction must not reorder, corrupt, lose or duplicate records, including
// across the reliable (Fatal-style) path and Flush-style barriers, in both modes.
func TestAsyncQueue_CompactionPreservesOrderAndContent(t *testing.T) {
	t.Parallel()
	for name, cfg := range asyncCompactModes() {
		cfg.OnFull = AsyncBlock
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sink := &asyncTestWriter{}
			w := NewAsyncJSONWriter(sink, cfg)

			const total = 2000
			big := strings.Repeat("y", 6<<10)
			want := make([]string, 0, total)
			for i := range total {
				line := fmt.Sprintf(`{"i":%d}`, i)
				if i%97 == 0 {
					line = fmt.Sprintf(`{"i":%d,"big":"%s"}`, i, big)
				}
				want = append(want, line)
				w.enqueueAsync(oversizedRecord(line), i == total-1) // last one rides the barrier
			}
			if err := w.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}

			got := strings.Split(strings.TrimRight(strings.Join(sink.snapshot(), "\n"), "\n"), "\n")
			if len(got) != len(want) {
				t.Fatalf("got %d records, want %d", len(got), len(want))
			}
			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("record %d differs: got %.80q want %.80q", i, got[i], want[i])
				}
			}
		})
	}
}

// Records that already fit their buffer are queued untouched, and the compact
// copy does not alias the source.
func TestAsyncQueue_CompactForQueueRules(t *testing.T) {
	t.Parallel()
	w := NewAsyncJSONWriter(&asyncTestWriter{}, AsyncConfig{Queue: 4})
	defer func() { _ = w.Close() }()

	plain := bytes.NewBuffer(make([]byte, 0, bufMediumSize))
	plain.WriteString("small\n")
	if it := w.compactForQueue(plain); it.compact || it.buf != plain {
		t.Error("record in a right-sized buffer was copied")
	}

	oversized := oversizedRecord("small")
	it := w.compactForQueue(oversized)
	if !it.compact || it.buf == oversized || it.buf.String() != "small\n" || it.buf.Cap() > 2*bufMediumSize {
		t.Errorf("small record in a 32 KiB buffer not compacted: compact=%v cap=%d %q", it.compact, it.buf.Cap(), it.buf.String())
	}

	bigRec := bytes.NewBuffer(make([]byte, 0, bufXLargeSize))
	bigRec.WriteString(strings.Repeat("z", bufMediumSize+1))
	if it := w.compactForQueue(bigRec); it.compact || it.buf != bigRec {
		t.Error("record over 2 KiB was compacted")
	}
}

// A buffer that grew once (4 KiB) still pins twice what a small record needs,
// so it is compacted too; only a buffer already at the 2 KiB class is queued as is.
func TestAsyncQueue_CompactsFirstGrowthClass(t *testing.T) {
	t.Parallel()
	w := NewAsyncJSONWriter(&asyncTestWriter{}, AsyncConfig{Queue: 4})
	defer func() { _ = w.Close() }()

	grown := bytes.NewBuffer(make([]byte, 0, 2*bufMediumSize))
	grown.WriteString("small\n")
	it := w.compactForQueue(grown)
	if !it.compact || it.buf == grown || it.buf.String() != "small\n" || it.buf.Cap() > bufMediumSize {
		t.Errorf("small record in a 4 KiB buffer not compacted: compact=%v cap=%d %q", it.compact, it.buf.Cap(), it.buf.String())
	}
}

// A reliable (Fatal) item is compacted like any other, with its barrier on the
// compacted item, so a burst of concurrent Fatals does not pin a pooled-size
// buffer each. The drainer is replaced by the test so the queued item can be
// inspected before it is written.
func TestAsyncQueue_ReliableItemIsCompactedAndKeepsItsBarrier(t *testing.T) {
	t.Parallel()
	w := NewJSONWriter(io.Discard)
	w.async = &jsonAsync{ch: make(chan jsonAsyncItem, 1), done: make(chan struct{})}
	w.async.compactPool.New = func() any { return bytes.NewBuffer(make([]byte, 0, bufMediumSize)) }

	done := make(chan struct{})
	go func() {
		defer close(done)
		w.enqueueAsync(oversizedRecord(`{"level":"FATAL"}`), true)
	}()
	it := <-w.async.ch
	if it.barrier == nil {
		t.Fatal("reliable item lost its barrier")
	}
	if !it.compact || it.buf.Cap() > bufMediumSize || it.buf.String() != "{\"level\":\"FATAL\"}\n" {
		t.Errorf("reliable item not compacted: compact=%v cap=%d %q", it.compact, it.buf.Cap(), it.buf.String())
	}
	select {
	case <-done:
		t.Fatal("enqueueAsync returned before its barrier was acknowledged")
	default:
	}
	close(it.barrier)
	<-done
}
