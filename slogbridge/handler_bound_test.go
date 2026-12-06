package slogbridge_test

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	velocity "github.com/tensorfoundrylabs/velocity/v2"
	slogbridge "github.com/tensorfoundrylabs/velocity/v2/slogbridge"
)

var updateGolden = flag.Bool("update", false, "rewrite slogbridge golden files")

type lazyValue struct{ v slog.Value }

func (l lazyValue) LogValue() slog.Value { return l.v }

type boundCtxKey struct{}

// boundScenarios exercise WithAttrs/WithGroup/context-field/record-attr
// interplay. Each runs well past prefixBuildAfter writes so both the uncached
// and the prefix-cached JSON paths are covered. The golden file was captured
// from the pre-With implementation, so a diff means the output changed.
var boundScenarios = []struct {
	name string
	run  func(ctx context.Context, h *slogbridge.Handler, emit func(*slog.Logger))
}{
	{"attr_kinds", func(_ context.Context, h *slogbridge.Handler, emit func(*slog.Logger)) {
		emit(slog.New(h.WithAttrs([]slog.Attr{
			slog.String("s", "a\"b"), slog.Int64("i", -7), slog.Uint64("u", 9),
			slog.Float64("f", 1.5), slog.Bool("b", true),
			slog.Time("t", time.Date(2024, 1, 2, 3, 4, 5, 6, time.UTC)),
			slog.Duration("d", 1500*time.Millisecond),
			slog.Any("e", errors.New("boom")),
			slog.Any("m", map[string]int{"x": 1}),
		})))
	}},
	{"group_then_attrs", func(_ context.Context, h *slogbridge.Handler, emit func(*slog.Logger)) {
		emit(slog.New(h.WithGroup("g").WithAttrs([]slog.Attr{slog.String("k", "v")})))
	}},
	{"attrs_group_attrs", func(_ context.Context, h *slogbridge.Handler, emit func(*slog.Logger)) {
		emit(slog.New(h.
			WithAttrs([]slog.Attr{slog.String("top", "1")}).
			WithGroup("a").
			WithAttrs([]slog.Attr{slog.Int("x", 2)}).
			WithGroup("b").
			WithAttrs([]slog.Attr{slog.Int("y", 3), slog.Group("n", slog.Int("z", 4))})))
	}},
	{"chained_attrs", func(_ context.Context, h *slogbridge.Handler, emit func(*slog.Logger)) {
		emit(slog.New(h.WithAttrs([]slog.Attr{slog.Int("a", 1)}).WithAttrs([]slog.Attr{slog.Int("b", 2)})).With("c", 3))
	}},
	{"empty_and_valuer", func(_ context.Context, h *slogbridge.Handler, emit func(*slog.Logger)) {
		emit(slog.New(h.WithAttrs([]slog.Attr{
			{},
			slog.Group("empty"), slog.Group("", slog.String("inline", "yes")),
			slog.Any("lv", lazyValue{slog.StringValue("resolved")}),
			slog.Any("lvg", lazyValue{slog.GroupValue(slog.Int("p", 1), slog.Int("q", 2))}),
			slog.Any("lvl", lazyValue{slog.AnyValue(lazyValue{slog.Int64Value(5)})}),
		})))
	}},
	{"context_fields_order", func(_ context.Context, h *slogbridge.Handler, emit func(*slog.Logger)) {
		hh := h.WithContextFields(func(ctx context.Context, sink slogbridge.FieldSink) {
			if v, ok := ctx.Value(boundCtxKey{}).(string); ok {
				sink.Add(velocity.String("ctx", v))
				sink.Add(velocity.Secure("sec", "pw"))
			}
		})
		emit(slog.New(hh.WithGroup("g").WithAttrs([]slog.Attr{slog.String("bound", "b")})))
	}},
	{"secure_tag", func(_ context.Context, h *slogbridge.Handler, emit func(*slog.Logger)) {
		emit(slog.New(h.WithAttrs([]slog.Attr{slog.String("tok", "t")})))
	}},
}

func runBoundScenario(t *testing.T, idx int) string {
	t.Helper()
	var buf bytes.Buffer
	l := velocity.New(velocity.WithProduction(), velocity.WithStructuredOutput(&buf), velocity.WithLevels(velocity.LevelDebug))
	ctx := context.WithValue(context.Background(), boundCtxKey{}, "from-ctx")
	ts := time.Date(2024, 5, 6, 7, 8, 9, 123456789, time.UTC)
	boundScenarios[idx].run(ctx, slogbridge.NewHandler(l), func(sl *slog.Logger) {
		for i := range 8 {
			// Fixed record times keep the output deterministic.
			rec := slog.NewRecord(ts, slog.LevelInfo, "msg <secure>pw</secure>", 0)
			rec.AddAttrs(slog.Int("rec", i), slog.Group("rg", slog.String("k", "v")))
			_ = sl.Handler().Handle(ctx, rec)
			rec = slog.NewRecord(ts, slog.LevelWarn, "fixed", 0)
			rec.AddAttrs(slog.Int("n", i))
			_ = sl.Handler().Handle(ctx, rec)
		}
	})
	if err := l.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	return buf.String()
}

// TestHandler_BoundAttrsOutputUnchanged pins the JSON output of every
// WithAttrs/WithGroup shape to a golden captured before WithAttrs bound its
// fields through Logger.With.
func TestHandler_BoundAttrsOutputUnchanged(t *testing.T) {
	for i, sc := range boundScenarios {
		t.Run(sc.name, func(t *testing.T) {
			got := runBoundScenario(t, i)
			path := filepath.Join("testdata", "bound_"+sc.name+".golden")
			if *updateGolden {
				if err := os.MkdirAll("testdata", 0o750); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path) //nolint:gosec // path built from the fixed scenario table
			if err != nil {
				t.Fatalf("read golden: %v", err)
			}
			if got != string(want) {
				t.Errorf("output changed\n got: %s\nwant: %s", got, want)
			}
		})
	}
}

// With snapshots its parent's level, so a bound handler must keep following
// the backing logger in both directions after the handler exists. The writers
// are configured at info, which is as low as the logger can usefully go.
func TestHandler_BoundAttrsFollowLoggerLevel(t *testing.T) {
	t.Parallel()
	// Attrs bind lazily, so run once before and once after the switch.
	for _, warm := range []bool{false, true} {
		t.Run(map[bool]string{false: "unbound", true: "bound"}[warm], func(t *testing.T) {
			t.Parallel()
			checkBoundAttrsFollowLoggerLevel(t, warm)
		})
	}
}

func checkBoundAttrsFollowLoggerLevel(t *testing.T, warm bool) {
	t.Helper()
	var buf bytes.Buffer
	l := velocity.New(velocity.WithProduction(), velocity.WithStructuredOutput(&buf), velocity.WithLevels(velocity.LevelInfo))
	l.SetLevel(velocity.LevelError) // before the handler exists
	h := slogbridge.NewHandler(l).WithAttrs([]slog.Attr{slog.String("k", "v")})
	sl := slog.New(h)
	ctx := context.Background()
	if warm {
		for range 16 {
			sl.Error("warm")
		}
		buf.Reset()
	}

	sl.Warn("below")
	// Handle can be called without Enabled, so it must gate itself too.
	_ = h.Handle(ctx, slog.NewRecord(time.Now(), slog.LevelWarn, "direct", 0))
	if buf.Len() != 0 {
		t.Fatalf("warn emitted at error level: %s", buf.String())
	}
	if h.Enabled(ctx, slog.LevelWarn) {
		t.Error("Enabled(warn) at error level")
	}

	l.SetLevel(velocity.LevelInfo) // lowered after the handler exists
	if !h.Enabled(ctx, slog.LevelInfo) {
		t.Error("Enabled(info) false after lowering level")
	}
	sl.Info("lowered")
	if !strings.Contains(buf.String(), `"lowered"`) || !strings.Contains(buf.String(), `"k":"v"`) {
		t.Fatalf("info not emitted after lowering level: %q", buf.String())
	}

	buf.Reset()
	l.SetLevel(velocity.LevelError) // raised after the handler exists
	sl.Warn("raised")
	_ = h.Handle(ctx, slog.NewRecord(time.Now(), slog.LevelWarn, "direct", 0))
	if buf.Len() != 0 {
		t.Fatalf("warn emitted after raising to error: %s", buf.String())
	}
	sl.Error("kept")
	if !strings.Contains(buf.String(), `"kept"`) {
		t.Fatalf("error dropped: %q", buf.String())
	}

	l.SetLevel(velocity.LevelOff)
	buf.Reset()
	sl.Log(ctx, slog.LevelError+8, "fatal")
	if buf.Len() != 0 {
		t.Fatalf("fatal emitted at off: %s", buf.String())
	}
}

// A handler over a nil logger stays inert however it is derived.
func TestHandler_BoundAttrsNilLogger(t *testing.T) {
	t.Parallel()
	h := slogbridge.NewHandler(nil).WithAttrs([]slog.Attr{slog.Int("a", 1)}).WithGroup("g").WithAttrs([]slog.Attr{slog.Int("b", 2)})
	if h.Enabled(context.Background(), slog.LevelError) {
		t.Error("nil-logger handler enabled")
	}
	rec := slog.NewRecord(time.Now(), slog.LevelError, "m", 0)
	if err := h.Handle(context.Background(), rec); err != nil {
		t.Fatalf("Handle: %v", err)
	}
}

// Records before and after the handler binds its attrs must be byte-identical
// to the ones a handler that has never bound produces. Each record is also
// written through a fresh handler, which handles exactly one record and so
// always takes the unbound path.
func TestHandler_BindingSwitchOutputIdentical(t *testing.T) {
	t.Parallel()
	attrs := []slog.Attr{slog.String("a", "x\"y"), slog.Int("n", 3), slog.Group("g", slog.Bool("ok", true))}
	ts := time.Date(2024, 5, 6, 7, 8, 9, 123456789, time.UTC)
	record := func(i int) slog.Record {
		rec := slog.NewRecord(ts, slog.LevelInfo, "msg", 0)
		rec.AddAttrs(slog.Int("i", i))
		return rec
	}
	newLogger := func(buf *bytes.Buffer) *velocity.Logger {
		return velocity.New(velocity.WithProduction(), velocity.WithStructuredOutput(buf), velocity.WithLevels(velocity.LevelDebug))
	}

	var warmBuf, freshBuf bytes.Buffer
	warmLog, freshLog := newLogger(&warmBuf), newLogger(&freshBuf)
	warm := slogbridge.NewHandler(warmLog).WithGroup("p").WithAttrs(attrs).WithAttrs([]slog.Attr{slog.Int("more", 1)})
	for i := range 10 {
		_ = warm.Handle(context.Background(), record(i))
		fresh := slogbridge.NewHandler(freshLog).WithGroup("p").WithAttrs(attrs).WithAttrs([]slog.Attr{slog.Int("more", 1)})
		_ = fresh.Handle(context.Background(), record(i))
	}
	if err := warmLog.Close(); err != nil {
		t.Fatal(err)
	}
	if err := freshLog.Close(); err != nil {
		t.Fatal(err)
	}
	if warmBuf.String() != freshBuf.String() {
		t.Errorf("output differs across the binding switch\n got: %s\nwant: %s", warmBuf.String(), freshBuf.String())
	}
	if n := strings.Count(warmBuf.String(), "\n"); n != 10 {
		t.Errorf("got %d records, want 10", n)
	}
}
