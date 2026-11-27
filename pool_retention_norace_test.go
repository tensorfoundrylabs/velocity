//go:build !race

package velocity

import (
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

// Non-zero size so the probe is a distinct heap object with its own finalizer.
type retentionProbe struct{ _ [64]byte }

// abandonFieldSlice takes a slice from the pool, stores a field that references
// a probe in it, and drops the slice without returning it, as Entry.Release
// does for a record that grew past the retention cap. The probe's finalizer
// reports when the collector reclaims it.
//
//go:noinline
func abandonFieldSlice(collected *atomic.Bool) {
	probe := &retentionProbe{}
	runtime.SetFinalizer(probe, func(*retentionProbe) { collected.Store(true) })
	s := GetFieldSlice()
	s = append(s, Any("probe", probe))
	_ = s
}

// An abandoned field array must be collectable by the next GC cycle. The pooled
// *[]Field wrapper GetFieldSlice recycles used to keep pointing at the array it
// handed out, pinning it (and anything its fields referenced) for a further
// cycle. Not parallel and excluded under -race, which perturbs pools and GC.
func TestGetFieldSlice_AbandonedArrayCollectedAfterOneGC(t *testing.T) {
	var collected atomic.Bool
	abandonFieldSlice(&collected)
	runtime.GC() // exactly one cycle
	deadline := time.Now().Add(2 * time.Second)
	for !collected.Load() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond) // finalizers run on their own goroutine
	}
	if !collected.Load() {
		t.Fatal("object referenced from an abandoned pooled field array survived a GC cycle")
	}
}
