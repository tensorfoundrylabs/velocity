//go:build !race

package callsite

import "testing"

// Not parallel: AllocsPerRun is process-wide. Excluded under -race.
func TestLookup_HitAllocatesNothing(t *testing.T) {
	pc, _ := here()
	Lookup(pc)
	if allocs := testing.AllocsPerRun(200, func() { Lookup(pc) }); allocs != 0 {
		t.Fatalf("hit allocates %v per lookup, want 0", allocs)
	}
}
