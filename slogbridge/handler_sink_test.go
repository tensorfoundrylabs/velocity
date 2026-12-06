package slogbridge_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	velocity "github.com/tensorfoundrylabs/velocity/v2"
	"github.com/tensorfoundrylabs/velocity/v2/slogbridge"
)

// A panicking extractor must still retire its sink: a recovered panic releases
// the entry, and a kept sink that stayed live would then inject fields into
// whichever record reuses it.
func TestSlogContextFields_PanickingExtractorRetiresSink(t *testing.T) {
	var buf bytes.Buffer
	l := newPoolLogger(&buf)
	t.Cleanup(func() { _ = l.Close() })
	var kept slogbridge.FieldSink
	panicking := slogbridge.NewHandler(l).WithContextFields(func(_ context.Context, sink slogbridge.FieldSink) {
		kept = sink
		sink.Add(velocity.String("before_panic", "yes"))
		panic("extractor failed")
	})
	plain := slog.New(slogbridge.NewHandler(l))
	for range 100 {
		func() {
			defer func() { _ = recover() }()
			_ = panicking.Handle(context.Background(), slog.NewRecord(time.Time{}, slog.LevelInfo, "boom", 0))
		}()
		kept.Add(velocity.String("stale", "injected"))
		kept.AddAll(velocity.String("stale2", "injected"))
		plain.Info("clean")
	}
	// The same stale sink used concurrently with ordinary logging.
	var stop atomic.Bool
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for !stop.Load() {
			kept.Add(velocity.String("stale", "injected"))
		}
	}()
	for range 2000 {
		plain.Info("clean")
	}
	stop.Store(true)
	wg.Wait()
	if strings.Contains(buf.String(), "stale") {
		t.Fatalf("sink kept after a panic injected fields into a later record:\n%s", buf.String())
	}
}

// Each extractor gets its own sink, retired as it returns: a sink kept by the
// first must write nothing while the second runs.
func TestSlogContextFields_EarlierExtractorSinkIsVoidInLaterOne(t *testing.T) {
	var buf bytes.Buffer
	l := newPoolLogger(&buf)
	t.Cleanup(func() { _ = l.Close() })
	var kept slogbridge.FieldSink
	h := slogbridge.NewHandler(l).
		WithContextFields(func(_ context.Context, sink slogbridge.FieldSink) {
			kept = sink
			sink.Add(velocity.String("first", "v"))
		}).
		WithContextFields(func(_ context.Context, sink slogbridge.FieldSink) {
			kept.Add(velocity.String("from_first_late", "x"))
			sink.Add(velocity.String("second", "v"))
		})
	slog.New(h).Info("m")
	out := buf.String()
	if strings.Contains(out, "from_first_late") {
		t.Fatalf("a retired sink wrote during a later extractor: %s", out)
	}
	if strings.Index(out, `"first"`) > strings.Index(out, `"second"`) || !strings.Contains(out, `"second":"v"`) {
		t.Fatalf("composition order or content wrong: %s", out)
	}
}

// A kept sink hammered from another goroutine while records are logged must
// write nothing and must not race with the handler (run under -race).
func TestSlogContextFields_KeptSinkHammeredConcurrentlyIsInert(t *testing.T) {
	var buf bytes.Buffer
	l := newPoolLogger(&buf)
	t.Cleanup(func() { _ = l.Close() })
	var kept slogbridge.FieldSink
	var once sync.Once
	h := slogbridge.NewHandler(l).WithContextFields(func(_ context.Context, sink slogbridge.FieldSink) {
		once.Do(func() { kept = sink }) // only the first record's sink is kept
		sink.Add(velocity.String("live", "yes"))
	})
	sl := slog.New(h)
	sl.Info("prime")

	var stop atomic.Bool
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for !stop.Load() {
			kept.Add(velocity.String("hammer", "x"))
			kept.AddAll(velocity.String("hammer2", "x"))
		}
	}()
	for range 2000 {
		sl.Info("record")
	}
	stop.Store(true)
	wg.Wait()
	if strings.Contains(buf.String(), "hammer") {
		t.Fatal("a retained sink wrote into a record")
	}
}

// Every exported method must be safe on a nil *Handler, like the rest of the
// library: nothing is logged and nothing panics.
func TestHandler_NilReceiverIsSafe(t *testing.T) {
	t.Parallel()

	var h *slogbridge.Handler
	ctx := context.Background()
	rec := slog.NewRecord(time.Now(), slog.LevelError, "msg", 0)
	tests := map[string]func(){
		"Enabled":               func() { _ = h.Enabled(ctx, slog.LevelError) },
		"Handle":                func() { _ = h.Handle(ctx, rec) },
		"WithAttrs":             func() { _ = h.WithAttrs([]slog.Attr{slog.Int("a", 1)}) },
		"WithAttrs empty":       func() { _ = h.WithAttrs(nil) },
		"WithGroup":             func() { _ = h.WithGroup("g") },
		"WithGroup empty":       func() { _ = h.WithGroup("") },
		"WithContextFields":     func() { _ = h.WithContextFields(func(context.Context, slogbridge.FieldSink) {}) },
		"WithContextFields nil": func() { _ = h.WithContextFields(nil) },
	}
	for name, call := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			call()
		})
	}
	if h.Enabled(ctx, slog.LevelError) {
		t.Fatal("a nil handler should not be enabled")
	}
	if err := h.Handle(ctx, rec); err != nil {
		t.Fatalf("Handle on a nil handler = %v, want nil", err)
	}
}
