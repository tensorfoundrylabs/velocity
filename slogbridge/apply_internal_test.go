package slogbridge

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	velocity "github.com/tensorfoundrylabs/velocity/v2"
)

// applyContextFields must work on an entry with nil or zero-capacity Fields (a
// pooled entry can come back that way once it held a very wide record), and the
// outcome must not depend on the entry's capacity.
func TestApplyContextFields_NilAndZeroCapacityFields(t *testing.T) {
	t.Parallel()

	big := make([]velocity.Field, 20)
	for i := range big {
		big[i] = velocity.Int("b", i)
	}
	addOne := func(_ context.Context, sink FieldSink) { sink.Add(velocity.String("a", "v")) }
	addMany := func(_ context.Context, sink FieldSink) { sink.AddAll(big...) }
	addNothing := func(context.Context, FieldSink) {}

	tests := []struct {
		name       string
		extractors []ContextFieldsFunc
		want       int
	}{
		{"none", nil, 0},
		{"one field", []ContextFieldsFunc{addOne}, 1},
		{"many fields", []ContextFieldsFunc{addMany}, 20},
		{"nothing", []ContextFieldsFunc{addNothing}, 0},
		{"composed in order", []ContextFieldsFunc{addOne, addMany, addOne}, 22},
	}
	targets := map[string]func() []velocity.Field{
		"nil":                func() []velocity.Field { return nil },
		"zero capacity":      func() []velocity.Field { return []velocity.Field{} },
		"small capacity":     func() []velocity.Field { return make([]velocity.Field, 0, 2) },
		"large capacity":     func() []velocity.Field { return make([]velocity.Field, 0, 64) },
		"one existing field": func() []velocity.Field { return []velocity.Field{velocity.String("k", "v")} },
	}
	for tname, newFields := range targets {
		for _, tc := range tests {
			t.Run(tname+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				entry := &velocity.Entry{Fields: newFields()}
				base := len(entry.Fields)
				applyContextFields(entry, tc.extractors, context.Background())
				if want := base + tc.want; len(entry.Fields) != want {
					t.Fatalf("got %d fields, want %d", len(entry.Fields), want)
				}
				if tc.name == "composed in order" && (entry.Fields[base].Key != "a" || entry.Fields[base+1].Key != "b" || entry.Fields[len(entry.Fields)-1].Key != "a") {
					t.Fatal("fields not in extractor order")
				}
			})
		}
	}
}

// A sink kept from a panicking extractor must be dead the moment the panic is
// recovered. The entry is caller-owned and inspected straight after the stale
// Add and AddAll, so nothing (not Reset on reuse, not a later record) can mask
// a write through a sink that was left live.
func TestApplyContextFields_PanicRetiresSinkBeforeEntryIsInspected(t *testing.T) {
	t.Parallel()

	entry := &velocity.Entry{}
	var kept FieldSink
	panicking := func(_ context.Context, sink FieldSink) {
		kept = sink
		sink.Add(velocity.String("before_panic", "yes"))
		panic("extractor failed")
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("the extractor's panic should propagate")
			}
		}()
		applyContextFields(entry, []ContextFieldsFunc{panicking}, context.Background())
	}()
	if len(entry.Fields) != 1 {
		t.Fatalf("entry has %d fields after the panic, want the 1 added before it", len(entry.Fields))
	}
	kept.Add(velocity.String("stale", "x"))
	kept.AddAll(velocity.String("stale2", "x"), velocity.String("stale3", "x"))
	if len(entry.Fields) != 1 {
		t.Fatalf("a sink kept past a panic wrote into the entry: %d fields, want 1", len(entry.Fields))
	}
}

// Adds made through a live sink from another goroutine are serialised with
// retirement: the goroutine keeps adding while the extractor runs and after it
// returns. Under -race an unguarded check-then-append races with retirement; and
// once applyContextFields returns the entry must never grow again.
func TestApplyContextFields_ConcurrentAddsAcrossRetirement(t *testing.T) {
	t.Parallel()

	entry := &velocity.Entry{}
	var stop atomic.Bool
	started := make(chan struct{})
	var wg sync.WaitGroup
	extractor := func(_ context.Context, sink FieldSink) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			close(started)
			for !stop.Load() {
				sink.Add(velocity.String("hammer", "x"))
				sink.AddAll(velocity.String("hammer2", "x"))
			}
		}()
		<-started
		// Let the goroutine add while the sink is live.
		for range 1000 {
			runtime.Gosched()
		}
	}
	applyContextFields(entry, []ContextFieldsFunc{extractor}, context.Background())
	after := len(entry.Fields)
	if after == 0 {
		t.Fatal("no field was added while the sink was live")
	}
	// Give the goroutine ample time to try again after retirement.
	for range 1000 {
		runtime.Gosched()
	}
	stop.Store(true)
	wg.Wait()
	if len(entry.Fields) != after {
		t.Fatalf("entry grew from %d to %d fields after the sink was retired", after, len(entry.Fields))
	}
}
