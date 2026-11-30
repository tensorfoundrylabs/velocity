//go:build !race

package velocity

import (
	"bytes"
	"testing"
)

// A repeated call site must cost no allocation: the PC buffer stays on the
// stack and the resolved site comes from the cache. Excluded under -race, where
// the detector changes allocation behaviour. Not parallel: AllocsPerRun is
// process-wide.
func TestCaptureCaller_CachedHitAllocatesNothing(t *testing.T) {
	l := callerTestLogger(&bytes.Buffer{})
	e := GetEntry()
	defer e.Release()
	probeInfo(l, e, false) // warm the cache

	allocs := testing.AllocsPerRun(200, func() { probeInfo(l, e, false) })
	if allocs != 0 {
		t.Fatalf("cached captureCaller allocates %v per call, want 0", allocs)
	}
}
