package callsite

import (
	"runtime"
	"strings"
	"sync"
	"testing"
)

const thisFile = "callsite_test.go"

func here() (uintptr, int) {
	pcs := [1]uintptr{}
	runtime.Callers(2, pcs[:])
	_, _, line, _ := runtime.Caller(1)
	return pcs[0], line
}

func TestLookup_ResolvesFileLineAndFunction(t *testing.T) {
	t.Parallel()
	pc, line := here()
	for range 2 { // second pass is a cache hit
		c := Lookup(pc)
		if c.PC != pc || c.File != thisFile || c.Line != line {
			t.Fatalf("got %+v, want pc %#x callsite_test.go:%d", c, pc, line)
		}
		if !strings.HasSuffix(c.Function, "TestLookup_ResolvesFileLineAndFunction") {
			t.Errorf("function %q", c.Function)
		}
	}
}

func TestLookup_UnknownPCNeverNil(t *testing.T) {
	t.Parallel()
	c := Lookup(1)
	if c == nil || c.PC != 1 || c.File != "" {
		t.Fatalf("unknown pc: %+v", c)
	}
}

// Two pcs sharing a slot must each get their own data, however the slot is
// overwritten between lookups.
func TestLookup_CollisionNeverReturnsAnotherPCsData(t *testing.T) {
	t.Parallel()
	pc, line := here()
	var other uintptr
	for cand := pc + 1; ; cand++ {
		if slot(cand) == slot(pc) {
			other = cand
			break
		}
	}
	for range 4 {
		if c := Lookup(pc); c.PC != pc || c.Line != line || c.File != thisFile {
			t.Fatalf("pc after collision: %+v", c)
		}
		if c := Lookup(other); c.PC != other {
			t.Fatalf("colliding pc got %+v, want pc %#x", c, other)
		}
	}
}

// Concurrent lookups over colliding and distinct pcs must stay consistent
// (run with -race).
func TestLookup_ConcurrentCollidingLookups(t *testing.T) {
	t.Parallel()
	pc, line := here()
	pcs := []uintptr{pc}
	for cand := pc + 1; len(pcs) < 4; cand++ {
		if slot(cand) == slot(pc) {
			pcs = append(pcs, cand)
		}
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 2000 {
				p := pcs[i%len(pcs)]
				c := Lookup(p)
				if c.PC != p {
					t.Errorf("pc %#x resolved to %#x", p, c.PC)
					return
				}
				if p == pc && (c.Line != line || c.File != thisFile) {
					t.Errorf("real pc resolved to %+v", c)
					return
				}
			}
		}()
	}
	wg.Wait()
}
