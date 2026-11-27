package slogbridge

import (
	"context"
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
