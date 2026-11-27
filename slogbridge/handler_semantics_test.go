package slogbridge_test

// slog handler-guide coverage: LogValuer resolution, empty/unnamed/nested
// group qualification, record time handling, Uint64 exactness without float
// round trips, and post-close dispatch behaviour.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"math"
	"strings"
	"testing"
	"time"

	velocity "github.com/tensorfoundrylabs/velocity/v2"
	slogbridge "github.com/tensorfoundrylabs/velocity/v2/slogbridge"
)

// newJSONBridgeLogger builds a logger whose structured JSON output is
// captured in buf; the console side is discarded.
func newJSONBridgeLogger(buf io.Writer) *velocity.Logger {
	return velocity.New(
		velocity.WithConsoleOutput(io.Discard),
		velocity.WithStructuredOutput(buf),
		velocity.WithStructuredLevel(velocity.LevelDebug),
		velocity.WithLevel(velocity.LevelDebug),
	)
}

// decodeLastJSONLineUseNumber parses the last structured line with UseNumber
// so integers compare as exact literals.
func decodeLastJSONLineUseNumber(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	s := strings.TrimSpace(buf.String())
	if idx := strings.LastIndex(s, "\n"); idx >= 0 {
		s = s[idx+1:]
	}
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		t.Fatalf("structured output is not valid JSON: %v\nline: %s", err, s)
	}
	return m
}

// TestSlogSemantics_LogValuerResolved: slog.LogValuer attributes must be
// resolved to their underlying value before conversion, in both WithAttrs
// (pre-converted) and record attrs (converted per Handle).
func TestSlogSemantics_LogValuerResolved(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	l := newJSONBridgeLogger(&buf)
	h := slogbridge.NewHandler(l)

	tick := slog.NewRecord(time.Now(), slog.LevelInfo, "logvaluer", 0)
	tick.AddAttrs(slog.Any("trace", logValuerTrace{}))
	if err := h.Handle(context.Background(), tick); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	m := decodeLastJSONLineUseNumber(t, &buf)
	if got, ok := m["trace"].(string); !ok || got != "trace-abc123" {
		t.Errorf("LogValuer attr not resolved to its string value: %#v", m["trace"])
	}
}

type logValuerTrace struct{}

func (logValuerTrace) LogValue() slog.Value {
	return slog.StringValue("trace-abc123")
}

// TestSlogSemantics_GroupQualification: group attrs inline under a dotted
// prefix; an attr group with an EMPTY key flattens into the current prefix
// (slog's unnamed-group rule); WithGroup("") is a no-op returning the same
// handler.
func TestSlogSemantics_GroupQualification(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	l := newJSONBridgeLogger(&buf)
	h := slogbridge.NewHandler(l)

	if got := h.WithGroup(""); got != h {
		t.Error("WithGroup(\"\") must return the same handler")
	}

	r := slog.NewRecord(time.Now(), slog.LevelInfo, "groups", 0)
	r.AddAttrs(
		slog.Attr{Key: "outer", Value: slog.GroupValue(
			slog.String("inner", "iv"),
			// Unnamed nested group: attrs flatten under "outer.".
			slog.Attr{Key: "", Value: slog.GroupValue(slog.String("flat", "fv"))},
		)},
	)
	if err := h.Handle(context.Background(), r); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	m := decodeLastJSONLineUseNumber(t, &buf)
	if got, ok := m["outer.inner"].(string); !ok || got != "iv" {
		t.Errorf("group attr not qualified: %#v", m["outer.inner"])
	}
	if got, ok := m["outer.flat"].(string); !ok || got != "fv" {
		t.Errorf("unnamed group not flattened under parent prefix: %#v", m["outer.flat"])
	}
}

func TestSlogContextFields_GroupAndOrder(t *testing.T) {
	t.Parallel()

	type requestKey struct{}
	fields := []velocity.Field{velocity.String("request_id", "req-123"), velocity.Int("attempt", 2)}
	ctx := context.WithValue(context.Background(), requestKey{}, fields)
	var buf bytes.Buffer
	l := newJSONBridgeLogger(&buf).With(velocity.String("application", "gateway"))
	h := slogbridge.NewHandler(l).WithContextFields(func(ctx context.Context, dst []velocity.Field) []velocity.Field {
		fields, _ := ctx.Value(requestKey{}).([]velocity.Field)
		return append(dst, fields...)
	})
	sl := slog.New(h).With("service", "orders").WithGroup("http").With("method", "GET").WithGroup("response")
	sl.LogAttrs(ctx, slog.LevelInfo, "request served", slog.Int("status", 200))

	out := buf.String()
	rest := out
	for _, field := range []string{
		`"application":"gateway"`,
		`"service":"orders"`,
		`"http.method":"GET"`,
		`"request_id":"req-123"`,
		`"attempt":2`,
		`"http.response.status":200`,
	} {
		_, after, found := strings.Cut(rest, field)
		if !found {
			t.Fatalf("missing or out-of-order field %s in %s", field, out)
		}
		rest = after
	}

	if fields[0].Key != "request_id" || fields[1].Key != "attempt" {
		t.Fatalf("context fields were changed: %v", fields)
	}
}

func TestSlogContextFields_OptionalAndLevel(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	l := newJSONBridgeLogger(&buf)
	calls := 0
	base := slogbridge.NewHandler(l)
	enriched := base.WithContextFields(func(_ context.Context, dst []velocity.Field) []velocity.Field {
		calls++
		return dst
	})
	sl := slog.New(enriched).With("service", "orders").WithGroup("http")

	l.SetLevel(velocity.LevelWarn)
	sl.Info("filtered")
	if calls != 0 || buf.Len() != 0 {
		t.Fatalf("filtered record invoked the extractor or logged: calls=%d, output=%q", calls, buf.String())
	}

	l.SetLevel(velocity.LevelInfo)
	sl.Info("visible")
	slog.New(base).Info("base unchanged")
	slog.New(enriched.WithContextFields(nil)).Info("disabled extractor")
	if calls != 1 || strings.Count(buf.String(), "\n") != 3 {
		t.Fatalf("expected three records and one extractor call: calls=%d, output=%q", calls, buf.String())
	}
}

// TestSlogSemantics_RecordTimeHandling: an explicit record time is preserved;
// a zero record time is normalised to now rather than emitted as
// 0001-01-01T00:00:00Z.
func TestSlogSemantics_RecordTimeHandling(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	l := newJSONBridgeLogger(&buf)
	h := slogbridge.NewHandler(l)

	fixed := time.Date(2024, 3, 1, 12, 30, 5, 0, time.UTC)
	explicit := slog.NewRecord(fixed, slog.LevelInfo, "explicit-time", 0)
	if err := h.Handle(context.Background(), explicit); err != nil {
		t.Fatalf("Handle explicit: %v", err)
	}
	if !strings.Contains(buf.String(), `"2024-03-01T12:30:05Z"`) {
		t.Errorf("explicit record time not preserved in JSON: %s", buf.String())
	}

	buf.Reset()
	before := time.Now().Add(-time.Second)
	zero := slog.NewRecord(time.Time{}, slog.LevelInfo, "zero-time", 0)
	if err := h.Handle(context.Background(), zero); err != nil {
		t.Fatalf("Handle zero-time: %v", err)
	}
	if strings.Contains(buf.String(), "0001-01-01T") {
		t.Errorf("zero record time emitted verbatim: %s", buf.String())
	}
	m := decodeLastJSONLineUseNumber(t, &buf)
	ts, ok := m["timestamp"].(string)
	if !ok {
		t.Fatalf("no timestamp field in JSON: %v", m)
	}
	parsed, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		t.Fatalf("timestamp %q not RFC3339: %v", ts, err)
	}
	if parsed.Before(before) {
		t.Errorf("normalised timestamp %v predates the call (%v)", parsed, before)
	}
}

// TestSlogSemantics_Uint64AttrExact: slog's KindUint64 must map to
// velocity.Uint64 and survive as an exact JSON integer literal — asserted via
// json.Number, never float64.
func TestSlogSemantics_Uint64AttrExact(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	l := newJSONBridgeLogger(&buf)
	sl := slogbridge.NewLogger(l)

	sl.Info(
		"uint64 attr",
		slog.Uint64("max", math.MaxUint64),
		slog.Uint64("maxInt64Plus1", uint64(math.MaxInt64)+1),
	)

	m := decodeLastJSONLineUseNumber(t, &buf)
	if got := m["max"]; got == nil {
		t.Fatalf("max attr missing: %v", m)
	} else if n, ok := got.(json.Number); !ok || n.String() != "18446744073709551615" {
		t.Errorf("MaxUint64 lost exactness through slog bridge: %#v", got)
	}
	if got, ok := m["maxInt64Plus1"].(json.Number); !ok || got.String() != "9223372036854775808" {
		t.Errorf("MaxInt64+1 lost exactness through slog bridge: %#v", m["maxInt64Plus1"])
	}
}

// TestSlogSemantics_PostCloseNoWritesNoPanic: after the backing logger's
// writer family is closed, Handle must not write, must not panic and must
// still return nil — closure is the logger's concern, not the handler's.
func TestSlogSemantics_PostCloseNoWritesNoPanic(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	l := newJSONBridgeLogger(&buf)
	if err := l.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	h := slogbridge.NewHandler(l)
	r := slog.NewRecord(time.Now(), slog.LevelInfo, "after close", 0)
	r.AddAttrs(slog.String("k", "v"))
	if err := h.Handle(context.Background(), r); err != nil {
		t.Fatalf("Handle after close returned error: %v", err)
	}
	if buf.Len() != 0 {
		t.Errorf("post-close Handle produced %d bytes of output: %q", buf.Len(), buf.String())
	}

	// Enabled still answers, and handler derivation stays panic-free.
	_ = h.Enabled(context.Background(), slog.LevelInfo)
	_ = h.WithAttrs([]slog.Attr{slog.String("a", "b")}).WithGroup("g")
}

func TestSlogContextFields_ComposeInOrder(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	l := newJSONBridgeLogger(&buf)
	add := func(key string) slogbridge.ContextFieldsFunc {
		return func(_ context.Context, dst []velocity.Field) []velocity.Field {
			return append(dst, velocity.String(key, "v"))
		}
	}
	base := slogbridge.NewHandler(l).WithContextFields(add("first"))
	both := base.WithContextFields(add("second"))
	slog.New(both).Info("both")
	slog.New(base).Info("only first")

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("want 2 records, got %q", buf.String())
	}
	if !strings.Contains(lines[0], `"first":"v"`) || !strings.Contains(lines[0], `"second":"v"`) ||
		strings.Index(lines[0], `"first"`) > strings.Index(lines[0], `"second"`) {
		t.Fatalf("extractors did not compose in order: %s", lines[0])
	}
	if strings.Contains(lines[1], `"second"`) {
		t.Fatalf("derived extractor leaked into its parent handler: %s", lines[1])
	}
}

func TestSlogContextFields_NilContextNormalised(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	h := slogbridge.NewHandler(newJSONBridgeLogger(&buf)).WithContextFields(
		func(ctx context.Context, dst []velocity.Field) []velocity.Field {
			if ctx.Value("anything") != nil { // would panic on a nil ctx
				t.Error("unexpected value")
			}
			return append(dst, velocity.String("seen", "yes"))
		},
	)
	rec := slog.NewRecord(time.Now(), slog.LevelInfo, "direct", 0)
	//nolint:staticcheck // A nil context is exactly what this test exercises.
	if err := h.Handle(nil, rec); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"seen":"yes"`) {
		t.Fatalf("extractor did not run: %s", buf.String())
	}
}

// An extractor that returns storage it owns must not have that array adopted
// by the entry: record attributes would append into its spare capacity and
// Release would pool it.
func TestSlogContextFields_ForeignSliceNotAdopted(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	static := make([]velocity.Field, 1, 16)
	static[0] = velocity.String("static", "v")
	h := slogbridge.NewHandler(newJSONBridgeLogger(&buf)).WithContextFields(
		func(_ context.Context, dst []velocity.Field) []velocity.Field {
			if len(dst) == 0 {
				return static
			}
			return append(dst, static...)
		},
	)
	slog.New(h).Info("one", "a", 1)
	slog.New(h).Info("two", "b", 2)

	if static[0].Key != "static" || len(static) != 1 {
		t.Fatalf("extractor storage was modified: %v", static)
	}
	if spare := static[:cap(static)][1]; spare.Key != "" {
		t.Fatalf("record attribute written into extractor spare capacity: %v", spare)
	}
	if !strings.Contains(buf.String(), `"static":"v"`) || !strings.Contains(buf.String(), `"b":2`) {
		t.Fatalf("fields missing: %s", buf.String())
	}
}

func TestSlogContextFields_ShrinkingExtractorIgnored(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	shrink := func(_ context.Context, dst []velocity.Field) []velocity.Field { return dst[:0] }
	h := slogbridge.NewHandler(newJSONBridgeLogger(&buf)).WithContextFields(shrink)
	slog.New(h).With("kept", "yes").Info("msg")
	if !strings.Contains(buf.String(), `"kept":"yes"`) {
		t.Fatalf("shrinking extractor dropped existing fields: %s", buf.String())
	}
}
