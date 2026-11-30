package slogbridge

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	velocity "github.com/tensorfoundrylabs/velocity/v2"
)

// The binding schedule: nothing before bindAfter records, a child once the
// threshold record has been handled, and no state shared with derived handlers.
func TestHandler_BindsAfterThreshold(t *testing.T) {
	t.Parallel()
	l := velocity.New(velocity.WithProduction(), velocity.WithStructuredOutput(io.Discard))
	h, _ := NewHandler(l).WithAttrs([]slog.Attr{slog.Int("a", 1)}).(*Handler)
	rec := slog.NewRecord(time.Unix(1, 0), slog.LevelInfo, "m", 0)

	if h.state.bound.Load() != nil {
		t.Fatal("bound at creation")
	}
	for i := 1; i < bindAfter; i++ {
		_ = h.Handle(context.Background(), rec)
		if h.state.bound.Load() != nil {
			t.Fatalf("bound after %d records, want %d", i, bindAfter)
		}
	}
	_ = h.Handle(context.Background(), rec)
	if h.state.bound.Load() == nil {
		t.Fatalf("not bound after %d records", bindAfter)
	}

	// Derived handlers start their own count, whatever state the parent is in.
	g, _ := h.WithGroup("g").(*Handler)
	c := h.WithContextFields(func(context.Context, FieldSink) {})
	if g.state.bound.Load() != nil || c.state.bound.Load() != nil || g.state.handled.Load() != 0 || c.state.handled.Load() != 0 {
		t.Error("derived handler inherited binding state")
	}
}
