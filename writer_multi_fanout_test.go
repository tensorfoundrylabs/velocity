package velocity

import (
	"fmt"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
)

func countingWriter(n *atomic.Int64) *WriterFunc {
	w := WriterFunc(func(*Entry) error {
		n.Add(1)
		return nil
	})
	return &w
}

// The fan-out slice must track the writer set through add, replace and remove,
// in registration order, or a Write would send on a closed channel or miss a
// writer.
func TestMultiWriter_FanOutFollowsAddReplaceRemove(t *testing.T) {
	t.Parallel()
	mw := NewMultiWriter()
	defer func() { _ = mw.Close() }()

	var a1, a2, b, c atomic.Int64
	mw.AddWriter("a", countingWriter(&a1))
	mw.AddWriter("b", countingWriter(&b))
	mw.AddWriter("c", countingWriter(&c))
	mw.RemoveWriter("b")
	mw.AddWriter("a", countingWriter(&a2)) // replaces: a re-registers behind c

	mw.mu.RLock()
	names := slices.Clone(mw.fanOutNames)
	consistent := len(mw.fanOut) == len(mw.writeChans) && len(mw.fanOutNames) == len(mw.fanOut)
	for i, name := range mw.fanOutNames {
		if mw.writeChans[name] != mw.fanOut[i] {
			consistent = false
		}
	}
	mw.mu.RUnlock()
	if !slices.Equal(names, []string{"c", "a"}) {
		t.Errorf("fan-out order %v, want [c a]", names)
	}
	if !consistent {
		t.Error("fan-out slice disagrees with writeChans")
	}

	for range 5 {
		e := GetEntry()
		e.SetMessage("m")
		if err := mw.Write(e); err != nil {
			t.Fatalf("Write: %v", err)
		}
		e.Release()
	}
	e := GetEntry()
	e.SetMessage("reliable")
	if err := mw.WriteReliable(e); err != nil {
		t.Fatalf("WriteReliable: %v", err)
	}
	e.Release()

	// WriteReliable returns only after every registered worker has processed
	// everything before it, so these counts are final.
	if a2.Load() != 6 || c.Load() != 6 {
		t.Errorf("a=%d c=%d, want 6 each", a2.Load(), c.Load())
	}
	if b.Load() != 0 || a1.Load() != 0 {
		t.Errorf("removed or replaced writers received entries: b=%d old-a=%d", b.Load(), a1.Load())
	}
}

// Writes racing registration changes must never panic or race (-race), and a
// writer that stays registered throughout sees every accepted entry.
func TestMultiWriter_ConcurrentFanOutChurn(t *testing.T) {
	t.Parallel()
	mw := NewMultiWriter()

	var stable atomic.Int64
	mw.AddWriter("stable", countingWriter(&stable))

	stop := make(chan struct{})
	var wg sync.WaitGroup
	for g := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			name := fmt.Sprintf("churn-%d", g)
			var n atomic.Int64
			for {
				select {
				case <-stop:
					return
				default:
				}
				mw.AddWriter(name, countingWriter(&n))
				mw.RemoveWriter(name)
			}
		}()
	}

	const writes = 100 // below the worker queue depth, so nothing is dropped
	for range writes {
		e := GetEntry()
		e.SetMessage("m")
		if err := mw.Write(e); err != nil {
			t.Errorf("Write: %v", err)
		}
		e.Release()
		runtime.Gosched() // let the churners interleave
	}
	close(stop)
	wg.Wait()
	if err := mw.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if got := stable.Load(); got != writes {
		t.Errorf("stable writer saw %d entries, want %d", got, writes)
	}
}
