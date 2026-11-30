package slogbridge_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	velocity "github.com/tensorfoundrylabs/velocity/v2"
	slogbridge "github.com/tensorfoundrylabs/velocity/v2/slogbridge"
)

type levelOffValuer struct{ l *velocity.Logger }

func (o levelOffValuer) LogValue() slog.Value {
	o.l.SetLevel(velocity.LevelOff)
	return slog.StringValue("v")
}

type levelOffKey struct{}

func levelBacking(buf *bytes.Buffer) *velocity.Logger {
	return velocity.New(
		velocity.WithStructuredOutput(buf),
		velocity.WithConsoleOutput(nil),
		velocity.WithLevel(velocity.LevelDebug),
		velocity.WithStructuredLevel(velocity.LevelDebug),
	)
}

// A callback (extractor or LogValuer) that raises the backing logger's level
// mid-record must drop that record whether or not the handler has bound its
// attrs yet: the unbound path re-reads the live level in LogEntry, and the
// bound child is pinned at Debug so it needs the handler to do the same.
func TestHandler_CallbackLevelChangeDropsRecordOnBothSidesOfBinding(t *testing.T) {
	t.Parallel()
	attrs := []slog.Attr{slog.String("svc", "x")}
	for _, tc := range []struct {
		name string
		run  func(backing *velocity.Logger, sl *slog.Logger, ctx context.Context)
		wrap func(backing *velocity.Logger, h *slogbridge.Handler) *slogbridge.Handler
	}{
		{
			name: "logvaluer",
			run: func(backing *velocity.Logger, sl *slog.Logger, ctx context.Context) {
				sl.InfoContext(ctx, "rec", "off", levelOffValuer{backing})
			},
			wrap: func(_ *velocity.Logger, h *slogbridge.Handler) *slogbridge.Handler { return h },
		},
		{
			name: "extractor",
			run: func(_ *velocity.Logger, sl *slog.Logger, ctx context.Context) {
				sl.InfoContext(ctx, "rec")
			},
			wrap: func(backing *velocity.Logger, h *slogbridge.Handler) *slogbridge.Handler {
				return h.WithContextFields(func(ctx context.Context, sink slogbridge.FieldSink) {
					if ctx.Value(levelOffKey{}) != nil {
						backing.SetLevel(velocity.LevelOff)
					}
					sink.Add(velocity.String("x", "y"))
				})
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, withAttrs := range []bool{false, true} {
				var buf bytes.Buffer
				backing := levelBacking(&buf)
				h := tc.wrap(backing, slogbridge.NewHandler(backing))
				var sh slog.Handler = h
				if withAttrs {
					sh = h.WithAttrs(attrs)
				}
				sl := slog.New(sh)
				ctx := context.WithValue(context.Background(), levelOffKey{}, 1)
				// Eight records straddle the binding threshold of four.
				for range 8 {
					backing.SetLevel(velocity.LevelDebug)
					tc.run(backing, sl, ctx)
				}
				if n := strings.Count(buf.String(), `"message":"rec"`); n != 0 {
					t.Errorf("withAttrs=%v: %d records emitted after the callback disabled the logger:\n%s", withAttrs, n, buf.String())
				}
			}
		})
	}
}

// A callback that does not touch the level must not lose records on either
// side of the switch.
func TestHandler_CallbackWithoutLevelChangeKeepsRecords(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	backing := levelBacking(&buf)
	h := slogbridge.NewHandler(backing).
		WithContextFields(func(_ context.Context, sink slogbridge.FieldSink) { sink.Add(velocity.String("x", "y")) }).
		WithAttrs([]slog.Attr{slog.String("svc", "x")})
	sl := slog.New(h)
	for range 8 {
		sl.Info("rec")
	}
	if n := strings.Count(buf.String(), `"message":"rec"`); n != 8 {
		t.Errorf("emitted %d of 8 records", n)
	}
}

// Deterministic concurrent case: another goroutine raises the level while the
// extractor is parked mid-record, after the handler's first level check.
func TestHandler_ConcurrentSetLevelDuringExtractorDropsBoundRecord(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	backing := levelBacking(&buf)
	parked := make(chan struct{})
	release := make(chan struct{})
	park := false
	h := slogbridge.NewHandler(backing).
		WithContextFields(func(_ context.Context, _ slogbridge.FieldSink) {
			if park {
				close(parked)
				<-release
			}
		}).
		WithAttrs([]slog.Attr{slog.String("svc", "x")})
	sl := slog.New(h)
	for range 8 { // bind first
		sl.Info("warm")
	}
	buf.Reset()

	park = true
	done := make(chan struct{})
	go func() {
		defer close(done)
		sl.Info("rec")
	}()
	<-parked
	backing.SetLevel(velocity.LevelError)
	close(release)
	<-done
	if buf.Len() != 0 {
		t.Errorf("record emitted after SetLevel(Error) landed mid-record: %s", buf.String())
	}
}
