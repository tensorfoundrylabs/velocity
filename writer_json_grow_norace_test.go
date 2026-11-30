//go:build !race

package velocity

import (
	"io"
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
