//go:build !race

package slogbridge_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"runtime"
	"strings"
	"testing"
	"time"

	velocity "github.com/tensorfoundrylabs/velocity/v2"
	"github.com/tensorfoundrylabs/velocity/v2/slogbridge"
)

// Excluded under -race: the detector makes sync.Pool allocate on every
// operation, so a zero-allocation assertion cannot hold there.

func TestSlogContextFields_OneFieldExtractorAllocatesNothing(t *testing.T) {
	// Not parallel: AllocsPerRun is process-wide.
	type idKey struct{}
	l := velocity.New(velocity.WithProduction(), velocity.WithStructuredOutput(discardSink{}))
	h := slogbridge.NewHandler(l).WithContextFields(func(ctx context.Context, sink slogbridge.FieldSink) {
		if id, ok := ctx.Value(idKey{}).(string); ok {
			sink.Add(velocity.String("request_id", id))
		}
	})
	ctx := context.WithValue(context.Background(), idKey{}, "req-123")
	rec := slog.NewRecord(time.Unix(1, 0), slog.LevelInfo, "msg", 0)
	allocs := testing.AllocsPerRun(200, func() { _ = h.Handle(ctx, rec) })
	if allocs != 0 {
		t.Fatalf("one-field extractor costs %v allocs per record, want 0", allocs)
	}
}

type discardSink struct{}

func (discardSink) Write(p []byte) (int, error) { return len(p), nil }

// Whether an extractor's fields survive must not depend on the capacity of the
// pooled entry the record happens to get. The static slice here is longer than
// a default entry (8) and shorter than a warmed one (16): a capacity-dependent
// rule keeps it at one capacity and drops it at the other. Not parallel, and
// excluded under -race, because it steers which pooled entry Handle receives.
func TestSlogContextFields_ResultIndependentOfPooledCapacity(t *testing.T) {
	static := make([]velocity.Field, 10)
	for i := range static {
		static[i] = velocity.Int("s"+string(rune('a'+i)), i)
	}
	run := func(warmCap int) string {
		var buf bytes.Buffer
		l := velocity.New(velocity.WithProduction(), velocity.WithStructuredOutput(&buf))
		h := slogbridge.NewHandler(l).WithContextFields(func(_ context.Context, sink slogbridge.FieldSink) { sink.AddAll(static...) })
		sl := slog.New(h)
		for range 20 {
			e := velocity.GetEntry()
			e.Fields = make([]velocity.Field, 0, warmCap)
			e.Release()
			sl.Info("m", "rec", 1)
		}
		_ = l.Close()
		return buf.String()
	}
	strip := func(s string) string { // drop timestamps
		out := make([]string, 0, 20)
		for line := range strings.SplitSeq(strings.TrimSpace(s), "\n") {
			_, rest, _ := strings.Cut(line, `"level"`)
			out = append(out, rest)
		}
		return strings.Join(out, "\n")
	}
	small, large := strip(run(8)), strip(run(16))
	if small != large {
		t.Fatalf("output depends on pooled entry capacity:\ncap 8:\n%s\ncap 16:\n%s", small, large)
	}
	if strings.Count(small, `"sj":9`) != 20 {
		t.Fatalf("static extractor fields missing from some records:\n%s", small)
	}
}

// With caller capture on, a record from a repeated call site must cost nothing
// extra: the PC resolves through the cache instead of CallersFrames.
func TestSlogHandler_CallerCaptureAllocatesNothing(t *testing.T) {
	// Not parallel: AllocsPerRun is process-wide.
	l := velocity.New(velocity.WithProduction(), velocity.WithStructuredOutput(io.Discard), velocity.WithCaller(true))
	h := slogbridge.NewHandler(l)
	var pcs [1]uintptr
	runtime.Callers(1, pcs[:])
	rec := slog.NewRecord(time.Unix(1, 0), slog.LevelInfo, "msg", pcs[0])
	ctx := context.Background()
	_ = h.Handle(ctx, rec) // warm the cache

	allocs := testing.AllocsPerRun(200, func() { _ = h.Handle(ctx, rec) })
	if allocs != 0 {
		t.Fatalf("record with caller capture costs %v allocs, want 0", allocs)
	}
}

// WithAttrs costs the handler and its field slice, as it did before attrs were
// bound to a child logger: the child is built only once a handler has logged.
func TestSlogWithAttrs_CreationAllocs(t *testing.T) {
	// Not parallel: AllocsPerRun is process-wide.
	l := velocity.New(velocity.WithProduction(), velocity.WithStructuredOutput(discardSink{}))
	h := slogbridge.NewHandler(l)
	attrs := []slog.Attr{slog.String("a", "x"), slog.Int("b", 2)}
	var sink slog.Handler
	allocs := testing.AllocsPerRun(200, func() { sink = h.WithAttrs(attrs) })
	_ = sink
	if allocs > 2 {
		t.Fatalf("WithAttrs(2 attrs) costs %v allocs, want <= 2", allocs)
	}
}

// A long-lived handler, once its attrs are bound, logs without allocating.
func TestSlogWithAttrs_SteadyStateAllocatesNothing(t *testing.T) {
	l := velocity.New(velocity.WithProduction(), velocity.WithStructuredOutput(discardSink{}))
	h := slogbridge.NewHandler(l).WithAttrs([]slog.Attr{slog.String("a", "x"), slog.Int("b", 2)})
	rec := slog.NewRecord(time.Unix(1, 0), slog.LevelInfo, "msg", 0)
	for range 32 { // past the binding threshold, with the pool warm
		_ = h.Handle(context.Background(), rec)
	}
	allocs := testing.AllocsPerRun(200, func() { _ = h.Handle(context.Background(), rec) })
	if allocs != 0 {
		t.Fatalf("steady state costs %v allocs per record, want 0", allocs)
	}
}
