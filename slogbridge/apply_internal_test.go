package slogbridge

import (
	"context"
	"testing"

	velocity "github.com/tensorfoundrylabs/velocity/v2"
)

// applyContextFields must work for nil and zero-capacity slices: a pooled entry
// can come back with no field storage, and indexing either slice (for an alias
// check, say) panics there.
func TestApplyContextFields_NilAndZeroCapacity(t *testing.T) {
	t.Parallel()

	static := []velocity.Field{velocity.String("s1", "v"), velocity.String("s2", "v")}
	big := make([]velocity.Field, 20)
	for i := range big {
		big[i] = velocity.Int("b", i)
	}
	appendOne := func(_ context.Context, dst []velocity.Field) []velocity.Field {
		return append(dst, velocity.String("a", "v"))
	}
	grow := func(_ context.Context, dst []velocity.Field) []velocity.Field {
		for range 20 {
			dst = append(dst, velocity.String("g", "v"))
		}
		return dst
	}
	returnNil := func(context.Context, []velocity.Field) []velocity.Field { return nil }
	fixed := func(out []velocity.Field) ContextFieldsFunc {
		return func(context.Context, []velocity.Field) []velocity.Field { return out }
	}

	tests := []struct {
		name       string
		extractors []ContextFieldsFunc
		want       int
	}{
		{"none", nil, 1},
		{"append", []ContextFieldsFunc{appendOne}, 2},
		{"static shorter than default capacity", []ContextFieldsFunc{fixed(static)}, 3},
		{"static longer than default capacity", []ContextFieldsFunc{fixed(big)}, 21},
		{"reallocating append", []ContextFieldsFunc{grow}, 21},
		{"nil result", []ContextFieldsFunc{returnNil}, 1},
		{"composed in order", []ContextFieldsFunc{appendOne, fixed(static), grow}, 24},
	}
	// Constructors, not values: subtests append into these slices.
	targets := map[string]func() (fields, scratch []velocity.Field){
		"nil fields, nil scratch":           func() ([]velocity.Field, []velocity.Field) { return nil, nil },
		"zero-cap fields, zero-cap scratch": func() ([]velocity.Field, []velocity.Field) { return []velocity.Field{}, []velocity.Field{} },
		"nil fields, scratch with capacity": func() ([]velocity.Field, []velocity.Field) { return nil, make([]velocity.Field, 0, 8) },
		"fields with capacity, nil scratch": func() ([]velocity.Field, []velocity.Field) { return make([]velocity.Field, 0, 8), nil },
		"one field, zero-cap scratch": func() ([]velocity.Field, []velocity.Field) {
			return []velocity.Field{velocity.String("k", "v")}, []velocity.Field{}
		},
		"one field, scratch with capacity": func() ([]velocity.Field, []velocity.Field) {
			return []velocity.Field{velocity.String("k", "v")}, make([]velocity.Field, 0, 8)
		},
	}
	for tname, newTarget := range targets {
		for _, tc := range tests {
			t.Run(tname+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				fields, scratch := newTarget()
				base := len(fields)
				got := applyContextFields(fields, scratch, tc.extractors, context.Background())
				// tc.want assumes one pre-existing field.
				if want := tc.want - 1 + base; len(got) != want {
					t.Fatalf("got %d fields, want %d", len(got), want)
				}
			})
		}
	}
}
