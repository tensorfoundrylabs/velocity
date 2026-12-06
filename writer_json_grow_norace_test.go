//go:build !race

package velocity

import (
	"bytes"
	"io"
	"math"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func growEntry(level Level, n int) *Entry {
	e := GetEntry()
	e.SetLevel(level)
	e.SetMessage("m")
	e.SetTime(time.Date(2026, 11, 30, 12, 0, 0, 1, time.UTC))
	e.Fields = append(e.Fields, String("k", strings.Repeat("x", n)))
	return e
}

// A record that outgrows the pooled buffer must be handed over by adopting the
// grown storage, not by copying it into a second array. The bounds are the
// counts with adoption (measured over repeated runs, stable); copying costs one
// more at every size. Not parallel: AllocsPerRun is process-wide. The collector
// is off for the measurement: a cycle empties the buffer pool, and the
// reallocation it forces inside the averaged runs pushed the count over the
// bound under GOGC pressure.
func TestAsyncJSONWrite_GrowthAdoptsStorage(t *testing.T) {
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	// A memory limit (GOMEMLIMIT) still forces collections with GC off,
	// which empties the buffer pool mid-measurement; lift it for the test.
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(math.MaxInt64))
	for _, tc := range []struct {
		name  string
		level Level
		size  int
		max   float64
	}{
		{"4K", LevelInfo, 4000, 2},
		{"20K", LevelInfo, 20000, 2},
		{"40K", LevelInfo, 40000, 3},
		{"fatal 40K", LevelFatal, 40000, 4},
	} {
		w := NewAsyncJSONWriter(io.Discard, AsyncConfig{})
		e := growEntry(tc.level, tc.size)
		for range 20 {
			_ = w.Write(e)
		}
		_ = w.Flush()
		got := testing.AllocsPerRun(300, func() { _ = w.Write(e) })
		_ = w.Flush()
		_ = w.Close()
		if got > tc.max {
			t.Errorf("%s: %.2f allocs per write, want <= %.0f", tc.name, got, tc.max)
		}
	}
}

// The first sync write on an empty pool grows the 2 KiB buffer once. With
// adoption the grown array (about 1.2x the record, by size class) is the only
// extra allocation; copying allocated a second of the same size. Bytes rather
// than malloc counts: the growth is a size, so it does not depend on how many
// small objects the harness and runtime allocate around it (an earlier
// count-based bound passed without adoption). The cost is taken over a cold
// write of a small record, which pays the same fixed overhead but never grows,
// and each side is a median so a stray background allocation cannot move it.
// Not parallel: it reads process-wide counters.
func TestSyncJSONWrite_ColdGrowthAdoptsStorage(t *testing.T) {
	const reps = 101
	const size = 4000
	coldWrite := func(n int) uint64 {
		deltas := make([]uint64, 0, reps)
		for range reps {
			w := NewJSONWriter(io.Discard)
			e := growEntry(LevelInfo, n)
			var a, b runtime.MemStats
			runtime.ReadMemStats(&a)
			_ = w.Write(e)
			runtime.ReadMemStats(&b)
			deltas = append(deltas, b.TotalAlloc-a.TotalAlloc)
		}
		slices.Sort(deltas)
		return deltas[reps/2]
	}
	base, grown := coldWrite(10), coldWrite(size)
	// Adoption adds about 4.9 KB over the control; the copy adds 9 KB. 1.6x the
	// record, 6.4 KB, sits between them.
	if extra, limit := grown-base, uint64(size*16/10); grown < base || extra > limit {
		t.Errorf("growing a %d B record cost %d B over a small one, want <= %d: the grown buffer is being copied", size, extra, limit)
	}
}

// Warm sync writes reuse the pooled buffer: growth handling must not add
// allocations once the pool holds a large enough one.
func TestSyncJSONWrite_WarmGrowthStaysAllocFree(t *testing.T) {
	for _, n := range []int{4000, 20000} {
		w := NewJSONWriter(io.Discard)
		e := growEntry(LevelInfo, n)
		for range 20 {
			_ = w.Write(e)
		}
		if got := testing.AllocsPerRun(300, func() { _ = w.Write(e) }); got != 0 {
			t.Errorf("size %d: %.2f allocs per warm write, want 0", n, got)
		}
	}
}

// lastLenWriter remembers the size of the last write, from any goroutine.
type lastLenWriter struct{ n atomic.Int64 }

func (w *lastLenWriter) Write(p []byte) (int, error) {
	w.n.Store(int64(len(p)))
	return len(p), nil
}

// Records between 28.7 KiB and 32 KiB are built by appends that grow the array
// from 28672 straight to 40960, past the pool's 32 KiB retention cap, so the
// grown array used to be dropped and every warm write regrew from 2 KiB (about
// a dozen allocations). Both shapes matter: one huge escape-heavy string, and
// many medium fields whose appends cross the size class mid-record. The
// collector is off: a cycle empties the pool and the refill lands in the
// averaged runs.
func TestJSONWrite_WarmNearXLargeSizeStaysAllocFree(t *testing.T) {
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	// A memory limit (GOMEMLIMIT) still forces collections with GC off,
	// which empties the buffer pool mid-measurement; lift it for the test.
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(math.MaxInt64))
	shapes := []struct {
		name string
		fill func(e *Entry)
	}{
		{"escape-heavy message", func(e *Entry) {
			// Each control byte encodes as a six-byte \u00XX escape.
			e.SetMessage(strings.Repeat("\x01", 5000))
		}},
		{"many fields", func(e *Entry) {
			e.SetMessage("m")
			val := strings.Repeat("v", 90)
			for i := range 300 {
				e.Fields = append(e.Fields, String("k", val+string(rune('a'+i%26))))
			}
		}},
	}
	for _, shape := range shapes {
		for _, async := range []bool{false, true} {
			var out lastLenWriter
			var w *JSONWriter
			if async {
				w = NewAsyncJSONWriter(&out, AsyncConfig{})
			} else {
				w = NewJSONWriter(&out)
			}
			e := GetEntry()
			e.SetLevel(LevelInfo)
			e.SetTime(time.Date(2026, 11, 30, 12, 0, 0, 1, time.UTC))
			shape.fill(e)
			for range 20 {
				_ = w.Write(e)
			}
			_ = w.Flush()
			if n := out.n.Load(); n <= 28672 || n > bufXLargeSize {
				t.Fatalf("%s: record is %d B, want in (28672, %d] so it exercises the skipped size class", shape.name, n, bufXLargeSize)
			}
			// Async hands the buffer back to the pool from the drainer, so a
			// bare loop races it and measures pool depth, not growth. A Flush
			// after each write makes the return happen-before the next write;
			// its own cost is measured separately and subtracted.
			step := func() {
				_ = w.Write(e)
				_ = w.Flush()
			}
			step()
			flushOnly := testing.AllocsPerRun(300, func() { _ = w.Flush() })
			got := testing.AllocsPerRun(300, step) - flushOnly
			_ = w.Close()
			e.Release()
			if got > 0 {
				t.Errorf("%s (async=%v): %.2f allocs per warm write, want 0", shape.name, async, got)
			}
		}
	}
}

// A record past the retention cap is dropped, but the pooled buffer it started
// in is untouched and must go back rather than be lost for the next write to
// reallocate. sync.Pool may hand it to a different P, so any of several rounds
// seeing it is enough; without the return none ever does.
func TestReleaseJSONBuf_OversizedRecordReturnsPooledBuffer(t *testing.T) {
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	// A memory limit (GOMEMLIMIT) still forces collections with GC off,
	// which empties the buffer pool mid-measurement; lift it for the test.
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(math.MaxInt64))
	w := NewJSONWriter(io.Discard)
	for range 20 {
		raw := w.getJSONBuffer()
		buf := newJSONBuf(raw)
		buf.writeString(strings.Repeat("a", bufXLargeSize+1))
		w.releaseJSONBuf(buf, raw)
		if w.getJSONBuffer() == raw {
			return
		}
	}
	t.Error("the pooled buffer was lost when its record outgrew the retention cap")
}

// paddedMarshaler returns a short JSON string followed by insignificant
// whitespace. json.Compact reserves room for its whole input in the encoder's
// array, so the record is small but the array it grows into is not.
type paddedMarshaler struct{ body, pad int }

func (p paddedMarshaler) MarshalJSON() ([]byte, error) {
	b := make([]byte, 0, p.body+p.pad+2)
	b = append(b, '"')
	b = append(b, strings.Repeat("x", p.body)...)
	b = append(b, '"')
	b = append(b, strings.Repeat(" ", p.pad)...)
	return b, nil
}

func settledHeap() uint64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

func manyFieldsEntry() *Entry {
	e := GetEntry()
	e.SetLevel(LevelInfo)
	e.SetMessage("m")
	e.SetTime(time.Date(2026, 11, 30, 12, 0, 0, 1, time.UTC))
	v := strings.Repeat("y", 90)
	for range 300 { // ~30 KiB grown field by field, so append crosses into the 40 KiB size class
		e.Fields = append(e.Fields, String("k", v))
	}
	return e
}

func paddedEntry() *Entry {
	e := GetEntry()
	e.SetLevel(LevelInfo)
	e.SetMessage("m")
	e.SetTime(time.Date(2026, 11, 30, 12, 0, 0, 1, time.UTC))
	e.Fields = append(e.Fields, Any("v", paddedMarshaler{body: 3000, pad: 1 << 20}))
	return e
}

// A padded marshaler's record is small, but json.Compact grows the encoder's
// array to hold its whole 1 MiB input. On the warm path the record fits the
// pooled buffer, so commit must copy it there rather than adopt (and pool
// ownership of) the grown array, which cost an extra allocation per write. The
// budget is what the marshaler allocates on its own plus Compact's one grow.
// Not parallel: AllocsPerRun is process-wide. The collector is off: a cycle
// empties the pool and the refill lands in the averaged runs.
func TestJSONWrite_WarmPaddedMarshalerAllocsBounded(t *testing.T) {
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	// A memory limit (GOMEMLIMIT) still forces collections with GC off,
	// which empties the buffer pool mid-measurement; lift it for the test.
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(math.MaxInt64))
	pm := paddedMarshaler{body: 3000, pad: 1 << 20}
	marshalOnly := testing.AllocsPerRun(20, func() { _, _ = pm.MarshalJSON() })

	run := func(t *testing.T, w *JSONWriter, flush func()) {
		// Flush allocates its own wait token; that is not the write's cost.
		budget := marshalOnly + 1 + testing.AllocsPerRun(30, flush)
		e := paddedEntry()
		defer e.Release()
		for range 10 {
			_ = w.Write(e)
			flush()
		}
		got := testing.AllocsPerRun(30, func() {
			_ = w.Write(e)
			flush()
		})
		if got > budget {
			t.Errorf("%.2f allocs per warm write, want <= %.0f (marshaler %.0f, Compact 1, plus flush)", got, budget, marshalOnly)
		}
	}
	t.Run("sync", func(t *testing.T) {
		run(t, NewJSONWriter(io.Discard), func() {})
	})
	t.Run("async", func(t *testing.T) {
		w := NewAsyncJSONWriter(io.Discard, AsyncConfig{})
		defer func() { _ = w.Close() }()
		run(t, w, func() { _ = w.Flush() })
	})
}

// A record that fits a pooled buffer must retain a pooled buffer's worth of
// heap, however large the array the encoder grew into. Measured as heap held
// per kept buffer. The bounds sit above the 32 KiB a pooled buffer holds and
// below what a pinned array costs: 1 MiB for the padded record, 40 KiB for the
// 30 KiB one, so the 30 KiB bound is tight enough that the size-class array
// fails it. Not parallel: the heap is process-wide.
//
// The sync case holds the buffer itself (the sequence writeSecure runs)
// instead of fetching it back from the pool: a collection empties a sync.Pool,
// and with a small GOMEMLIMIT one runs between the write and the Get, which
// made the earlier shape fail on a nil buffer rather than on retention.
func TestJSONRecord_RetainsOnlyPoolCapacity(t *testing.T) {
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	// A memory limit (GOMEMLIMIT) still forces collections with GC off,
	// which empties the buffer pool mid-measurement; lift it for the test.
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(math.MaxInt64))
	const n = 16

	for _, tc := range []struct {
		name      string
		mk        func() *Entry
		perBufMax uint64
	}{
		{"padded marshaler", paddedEntry, 128 << 10},
		{"30 KiB many small fields", manyFieldsEntry, 36 << 10},
	} {
		t.Run("sync pool/"+tc.name, func(t *testing.T) {
			kept := make([]*bytes.Buffer, 0, n)
			before := settledHeap()
			for range n {
				w := NewJSONWriter(io.Discard)
				e := tc.mk()
				raw := w.getJSONBuffer()
				buf := newJSONBuf(raw)
				w.formatJSONSecure(buf, e, false, redactedMark, nil)
				buf.writeByte('\n')
				w.releaseJSONBuf(buf, raw)
				e.Release()
				if raw.Cap() != bufXLargeSize {
					t.Fatalf("released buffer cap %d, want %d", raw.Cap(), bufXLargeSize)
				}
				kept = append(kept, raw)
			}
			per := (settledHeap() - before) / n
			runtime.KeepAlive(kept)
			if per > tc.perBufMax {
				t.Errorf("%d B of heap held per pooled buffer, want <= %d", per, tc.perBufMax)
			}
		})

		t.Run("async queue/"+tc.name, func(t *testing.T) {
			const depth = 16
			sink := newGatedSink()
			w := NewAsyncJSONWriter(sink, AsyncConfig{Queue: depth, OnFull: AsyncDrop})
			// The first record parks the drainer in the sink; the next depth fill the queue.
			e := tc.mk()
			_ = w.Write(e)
			e.Release()
			<-sink.entered
			before := settledHeap()
			for range depth {
				e := tc.mk()
				_ = w.Write(e)
				e.Release()
			}
			per := (settledHeap() - before) / depth
			if d := w.DroppedCount(); d != 0 {
				t.Fatalf("%d records dropped, queue was not filled as intended", d)
			}
			close(sink.release)
			_ = w.Close()
			if per > tc.perBufMax {
				t.Errorf("%d B of heap held per queue slot, want <= %d", per, tc.perBufMax)
			}
		})
	}
}
