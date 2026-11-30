//go:build !race

package velocity

import (
	"io"
	"runtime"
	"strings"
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
// more at every size. Not parallel: AllocsPerRun is process-wide.
func TestAsyncJSONWrite_GrowthAdoptsStorage(t *testing.T) {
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
// adoption that is the only buffer allocation; copying added a second.
func TestSyncJSONWrite_ColdGrowthAdoptsStorage(t *testing.T) {
	const reps = 200
	var total uint64
	for range reps {
		w := NewJSONWriter(io.Discard)
		e := growEntry(LevelInfo, 4000)
		var a, b runtime.MemStats
		runtime.ReadMemStats(&a)
		_ = w.Write(e)
		runtime.ReadMemStats(&b)
		total += b.Mallocs - a.Mallocs
	}
	// Measured 4.8 with adoption and 5.8 without (this harness counts its own entry setup); the bound sits midway.
	if avg := float64(total) / reps; avg > 5.3 {
		t.Errorf("cold sync write averaged %.2f mallocs, want <= 5.3", avg)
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
