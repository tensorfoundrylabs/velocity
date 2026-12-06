package velocity

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

// TestEntry_Buffer_LazyAlloc verifies that the entry buffer is not allocated
// until Buffer() is first called, and that Bytes/String return empty before then.
func TestEntry_Buffer_LazyAlloc(t *testing.T) {
	t.Parallel()

	e := GetEntry()

	// Buffer must be nil before first call — no eager alloc.
	if e.buffer != nil {
		t.Fatal("expected nil buffer before first Buffer() call")
	}

	if got := e.Bytes(); got != nil {
		t.Fatalf("Bytes() before Buffer() should be nil, got %v", got)
	}
	if got := e.String(); got != "" {
		t.Fatalf("String() before Buffer() should be empty, got %q", got)
	}

	// Buffer() must lazy-allocate and return a usable buffer.
	buf := e.Buffer()
	if buf == nil {
		t.Fatal("Buffer() returned nil")
	}

	buf.WriteString("hello")
	if got := e.String(); got != "hello" {
		t.Fatalf("expected %q, got %q", "hello", got)
	}
}

func TestEntry_ReferenceCount_PreventsEarlyPoolReturn(t *testing.T) {
	entry := GetEntry()
	entry.SetMessage("test")
	entry.written.Store(1)

	// Simulate async handler retaining entry
	entry.Retain()

	// Primary release
	entry.Release()

	// Entry should still be valid (not returned to pool)
	if entry.Message != "test" {
		t.Errorf("Expected 'test', got '%s'", entry.Message)
	}

	// Final release
	entry.Release()
}

func TestEntry_DoubleRelease_DoesNotPanic(t *testing.T) {
	entry := GetEntry()
	entry.SetMessage("test")
	entry.written.Store(1)

	entry.Release()

	defer func() {
		if r := recover(); r != nil {
			t.Errorf("Double release caused panic: %v", r)
		}
	}()

	entry.Release()
}

func TestEntry_ConcurrentRetainRelease(_ *testing.T) {
	var wg sync.WaitGroup
	const iterations = 1000

	for i := range iterations {
		entry := GetEntry()
		entry.SetMessage(fmt.Sprintf("test-%d", i))
		entry.written.Store(1)

		// Simulate multiple handlers retaining
		for range 5 {
			entry.Retain()
			wg.Add(1)
			go func() {
				defer wg.Done()
				// Intentional delay to simulate async work (not for synchronization)
				time.Sleep(time.Microsecond)
				entry.Release()
			}()
		}

		// Primary release
		entry.Release()
	}

	wg.Wait()
}

func TestEntry_GetEntry_SetsRefCountToOne(t *testing.T) {
	entry := GetEntry()

	if entry.refCount.Load() != 1 {
		t.Errorf("Expected refCount to be 1, got %d", entry.refCount.Load())
	}
}

func TestEntry_Reset_ClearsRefCount(t *testing.T) {
	entry := GetEntry()
	entry.Retain()

	entry.Reset()

	if entry.refCount.Load() != 0 {
		t.Errorf("Expected refCount to be 0 after Reset, got %d", entry.refCount.Load())
	}
}

func TestEntry_ReleaseWithoutWritten_ReturnsToPool(t *testing.T) {
	entry := GetEntry()
	entry.SetMessage("test")
	// Don't set written = true

	entry.Release()

	// A skipped dispatch still owns an acquired entry and must release it.
	if entry.refCount.Load() != -1 {
		t.Errorf("Expected pooled marker -1, got %d", entry.refCount.Load())
	}
}

func TestEntry_MultipleRetains_RequiresMultipleReleases(t *testing.T) {
	entry := GetEntry()
	entry.SetMessage("test")
	entry.written.Store(1)

	entry.Retain()
	entry.Retain()

	entry.Release()
	if entry.refCount.Load() != 2 {
		t.Errorf("Expected refCount to be 2, got %d", entry.refCount.Load())
	}

	entry.Release()
	if entry.refCount.Load() != 1 {
		t.Errorf("Expected refCount to be 1, got %d", entry.refCount.Load())
	}

	entry.Release()
	if entry.refCount.Load() != -1 {
		t.Errorf("Expected refCount to be -1 (pooled marker), got %d", entry.refCount.Load())
	}
}

func TestEntry_RaceCondition_SimulateAsyncHandler(t *testing.T) {
	var wg sync.WaitGroup
	const iterations = 100

	for i := range iterations {
		entry := GetEntry()
		entry.SetMessage(fmt.Sprintf("iteration-%d", i))
		entry.written.Store(1)

		// Simulate an async handler that needs to access the entry
		entry.Retain()
		wg.Add(1)
		go func(e *Entry, iteration int) {
			defer wg.Done()
			defer e.Release()

			// Intentional delay to simulate processing time (not for synchronization)
			time.Sleep(time.Microsecond * 10)

			// Access entry fields
			msg := e.Message
			expectedMsg := fmt.Sprintf("iteration-%d", iteration)
			if msg != expectedMsg {
				t.Errorf("Message corrupted: expected '%s', got '%s'", expectedMsg, msg)
			}
		}(entry, i)

		// Main goroutine releases immediately
		entry.Release()
	}

	wg.Wait()
}

func TestEntry_PoolReuse_AfterRelease(t *testing.T) {
	// Get first entry
	entry1 := GetEntry()
	entry1.SetMessage("first")
	entry1.written.Store(1)
	entry1.Release()

	// Get second entry - might be the same entry from pool
	entry2 := GetEntry()

	// Should have been reset
	if entry2.Message != "" {
		t.Errorf("Expected empty message after pool reuse, got '%s'", entry2.Message)
	}

	if entry2.refCount.Load() != 1 {
		t.Errorf("Expected refCount to be 1 for new entry, got %d", entry2.refCount.Load())
	}

	entry2.written.Store(1)
	entry2.Release()
}

func BenchmarkEntry_GetRelease(b *testing.B) {
	b.ReportAllocs()

	for range b.N {
		entry := GetEntry()
		entry.SetMessage("benchmark")
		entry.written.Store(1)
		entry.Release()
	}
}

func BenchmarkEntry_GetReleaseWithRetain(b *testing.B) {
	b.ReportAllocs()

	for range b.N {
		entry := GetEntry()
		entry.SetMessage("benchmark")
		entry.Retain()
		entry.written.Store(1)
		entry.Release()
		entry.Release()
	}
}

func BenchmarkEntry_ConcurrentRetainRelease(b *testing.B) {
	b.ReportAllocs()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			entry := GetEntry()
			entry.SetMessage("benchmark")
			entry.written.Store(1)

			var wg sync.WaitGroup
			for range 3 {
				entry.Retain()
				wg.Add(1)
				go func() {
					defer wg.Done()
					entry.Release()
				}()
			}

			entry.Release()
			wg.Wait()
		}
	})
}

// Release's field reset is observed through an alias of the backing array,
// without the pool put, so no other test can reacquire the entry mid-check. A
// retained small array is cleared through its capacity, not just its length.
func TestEntryRelease_ClearsFieldArrayThroughCapacity(t *testing.T) {
	t.Parallel()

	// Populate every slot of the 16-slot array, then shorten the slice, so a
	// reset that clears only len(Fields) leaves visible stale slots.
	backing := make([]Field, 16)
	for i := range backing {
		backing[i] = String("k", "v")
	}
	e := &Entry{Fields: backing[:3]}
	e.clearForPool()
	for i, f := range backing {
		if f != (Field{}) {
			t.Errorf("backing[%d] not cleared: %+v", i, f)
		}
	}
}

// clearForPool leaves every entry with usable storage whatever Fields it held:
// empty, with 1..64 capacity. A nil or zero-capacity slice must be replaced
// because GetEntry callers (the slog context sink appends straight onto
// Fields) expect capacity; an oversized one is dropped rather than pooled.
func TestEntryClearForPool_FieldStoragePostcondition(t *testing.T) {
	t.Parallel()

	tests := map[string][]Field{
		"oversized": make([]Field, 0, 65),
		"nil":       nil,
		"empty":     {},
		"populated": {String("k", "v")},
	}
	for name, fields := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := &Entry{Fields: fields}
			e.clearForPool()
			if cap(e.Fields) == 0 || cap(e.Fields) > 64 || len(e.Fields) != 0 {
				t.Fatalf("Fields len=%d cap=%d, want empty with 1..64 capacity", len(e.Fields), cap(e.Fields))
			}
		})
	}
}

func TestPutFieldSlice_RejectsZeroCapacity(t *testing.T) {
	t.Parallel()
	PutFieldSlice(nil)
	PutFieldSlice([]Field{})
	for range 50 {
		if s := GetFieldSlice(); cap(s) == 0 {
			t.Fatal("GetFieldSlice returned zero capacity")
		}
	}
}

// A released entry pins nothing and a reacquired one starts clean. Both halves
// are observed on the entry itself (prepare, then an alias of the array) rather
// than through the shared pool, which under -race drops puts at random.
func TestEntryPrepare_NoStaleFieldsOrPointers(t *testing.T) {
	t.Parallel()

	type payload struct{ n int }
	populate := func(backing []Field) {
		for i := range backing {
			backing[i] = Any("k", &payload{n: i})
		}
	}
	zeroed := func(t *testing.T, backing []Field) {
		t.Helper()
		for i, f := range backing {
			if f != (Field{}) {
				t.Errorf("backing[%d] retained: %+v", i, f)
			}
		}
	}

	t.Run("clear for pool then prepare", func(t *testing.T) {
		t.Parallel()
		backing := make([]Field, 8)
		populate(backing)
		e := &Entry{Fields: backing[:5], Message: "m", Caller: "c", Function: "f"}
		e.clearForPool()
		zeroed(t, backing)
		if e.Message != "" || e.Caller != "" || e.Function != "" || e.logger != nil {
			t.Fatalf("release left references: %+v", e)
		}
		e.prepare()
		if len(e.Fields) != 0 || e.refCount.Load() != 1 {
			t.Fatalf("len=%d refCount=%d after prepare", len(e.Fields), e.refCount.Load())
		}
		zeroed(t, backing)
	})

	t.Run("prepare clears non-empty length through capacity", func(t *testing.T) {
		t.Parallel()
		backing := make([]Field, 8)
		populate(backing)
		// An entry that reached the pool holding fields: len 3, with live slots
		// past it as well.
		e := &Entry{Fields: backing[:3], Level: LevelError, Line: 9, maybeSecure: true, forceTreeDisplay: true}
		e.written.Store(1)
		e.prepare()
		zeroed(t, backing)
		if len(e.Fields) != 0 || cap(e.Fields) != 8 {
			t.Fatalf("len=%d cap=%d, want empty with capacity kept", len(e.Fields), cap(e.Fields))
		}
		if e.Level != LevelInfo || e.Line != 0 || e.maybeSecure || e.forceTreeDisplay || e.written.Load() != 0 || e.statusKind != statusKindNone {
			t.Fatalf("scalars not reset: %+v", e)
		}
	})

	t.Run("shared release keeps fields until the last", func(t *testing.T) {
		t.Parallel()
		backing := make([]Field, 4)
		populate(backing)
		e := &Entry{Fields: backing[:2]}
		e.refCount.Store(1)
		e.Retain()
		e.Release()
		if got := e.refCount.Load(); got != 1 {
			t.Fatalf("refCount=%d after first of two releases, want 1", got)
		}
		for i := range backing[:2] {
			if backing[i] == (Field{}) {
				t.Fatalf("recycled while still retained at slot %d", i)
			}
		}
		e.Release()
	})
}

// A pooled entry must not keep its Time's *time.Location (and whatever a custom
// location pins) alive until it is next reused.
func TestEntryClearForPool_DropsTimeLocation(t *testing.T) {
	t.Parallel()

	e := &Entry{Fields: make([]Field, 0, 4)}
	e.SetTime(time.Unix(1_700_000_000, 5).In(time.FixedZone("custom", 3600)))
	e.clearForPool()
	if !e.Time.IsZero() || e.Time.Location() != time.UTC {
		t.Errorf("Time survives clearForPool: %v (location %v)", e.Time, e.Time.Location())
	}
}
