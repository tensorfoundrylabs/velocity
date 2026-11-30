//go:build !race

package velocity

import "testing"

// Guards against encoding the JSON prefix inside With. A child that never
// reaches the JSON writer must pay only for the Logger and its base-field
// slice; the prefix is built on first write. Excluded under -race because the
// detector changes allocation counts.
func TestWith_DoesNotEncodeJSONPrefixEagerly(t *testing.T) {
	l := New(WithProduction(), WithStructuredOutput(ioDiscardSink{}))
	if l.jsonWriter == nil {
		t.Fatal("test needs a JSON writer attached")
	}
	f1, f2 := String("service", "api"), String("region", "ap-southeast-2")
	allocs := testing.AllocsPerRun(200, func() { benchChild = l.With(f1, f2) })
	// Logger + base-field slice. Eager encoding adds the prefix string.
	if allocs != 2 {
		t.Fatalf("With allocates %v times, want 2 (eager prefix encoding adds a third)", allocs)
	}
	if child := l.With(f1, f2); child.jsonPrefix.built.Load() != nil {
		t.Fatal("With built the JSON prefix before any structured write")
	}
}

// The documented schedule: a child's first prefixBuildAfter-1 structured writes
// allocate nothing beyond With itself (Logger plus base-field slice), the write
// that builds the cache adds its two allocations (the prefix and its string),
// and a built child writes with none.
func TestWith_PrefixAllocationSchedule(t *testing.T) {
	root := New(WithProduction(), WithStructuredOutput(ioDiscardSink{}))
	f1, f2 := String("service", "api"), String("region", "ap-southeast-2")
	for writes := 0; writes <= prefixBuildAfter; writes++ {
		want := 2.0
		if writes == prefixBuildAfter {
			want = 4
		}
		got := testing.AllocsPerRun(200, func() {
			c := root.With(f1, f2)
			for range writes {
				c.Info("request served")
			}
		})
		if got != want {
			t.Errorf("With + %d writes: %v allocs, want %v", writes, got, want)
		}
	}
	built := root.With(f1, f2)
	for range prefixBuildAfter {
		built.Info("warm")
	}
	if got := testing.AllocsPerRun(200, func() { built.Info("request served") }); got != 0 {
		t.Errorf("steady write on a built child: %v allocs, want 0", got)
	}
}

// A request-scoped parent that spawns two children, each writing once, must not
// pay for a prefix build: the build is deferred to the prefixBuildAfter-th
// child. Three allocations per With on a one-field parent would be the
// signature of an early build.
func TestWith_RequestScopedParentTwoChildrenWriteOnce(t *testing.T) {
	root := New(WithProduction(), WithStructuredOutput(ioDiscardSink{}))
	a, b, c := String("request_id", "r1"), String("component", "db"), String("component", "cache")
	got := testing.AllocsPerRun(200, func() {
		r := root.With(a)
		r.With(b).Info("one")
		r.With(c).Info("two")
	})
	if got != 6 {
		t.Fatalf("request logger + two children writing once: %v allocs, want 6 (two per With)", got)
	}
}
