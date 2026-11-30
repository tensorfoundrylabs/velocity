package slogbridge_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	velocity "github.com/tensorfoundrylabs/velocity/v2"
	slogbridge "github.com/tensorfoundrylabs/velocity/v2/slogbridge"
)

// newTestLogger creates a logger writing to buf with colour disabled for easy assertion.
func newTestLogger(buf *bytes.Buffer) *velocity.Logger {
	return velocity.New(
		velocity.WithConsoleOutput(buf),
		velocity.WithColour(false),
		velocity.WithLevel(velocity.LevelDebug),
	)
}

func TestSlogHandler_NilLogger(t *testing.T) {
	t.Parallel()

	h := slogbridge.NewHandler(nil)

	ctx := context.Background()
	if h.Enabled(ctx, slog.LevelInfo) {
		t.Error("expected disabled for nil logger")
	}

	r := slog.NewRecord(time.Now(), slog.LevelInfo, "msg", 0)
	if err := h.Handle(ctx, r); err != nil {
		t.Fatalf("Handle on nil logger returned error: %v", err)
	}

	// WithAttrs and WithGroup must not panic.
	h2 := h.WithAttrs([]slog.Attr{slog.String("k", "v")})
	_ = h2.WithGroup("g")
}

func TestSlogHandler_BasicLogging(t *testing.T) {
	t.Parallel()
	buf := &bytes.Buffer{}
	l := newTestLogger(buf)
	sl := slogbridge.NewLogger(l)

	sl.Info("hello world")
	out := buf.String()
	if !strings.Contains(out, "hello world") {
		t.Errorf("expected output to contain 'hello world', got: %s", out)
	}
}

func TestSlogHandler_WithAttrs(t *testing.T) {
	t.Parallel()
	buf := &bytes.Buffer{}
	l := newTestLogger(buf)
	sl := slogbridge.NewLogger(l)

	sl = sl.With("component", "auth", "version", 3)
	sl.Info("login")

	out := buf.String()
	if !strings.Contains(out, "component") {
		t.Errorf("expected 'component' in output, got: %s", out)
	}
	if !strings.Contains(out, "auth") {
		t.Errorf("expected 'auth' in output, got: %s", out)
	}
}

func TestSlogHandler_WithGroup(t *testing.T) {
	t.Parallel()
	buf := &bytes.Buffer{}
	l := newTestLogger(buf)
	sl := slogbridge.NewLogger(l)

	sl = sl.WithGroup("server").With("host", "localhost")
	sl.Info("starting")

	out := buf.String()
	if !strings.Contains(out, "server.host") {
		t.Errorf("expected 'server.host' in output, got: %s", out)
	}
	if !strings.Contains(out, "localhost") {
		t.Errorf("expected 'localhost' in output, got: %s", out)
	}
}

func TestSlogHandler_LevelFiltering(t *testing.T) {
	t.Parallel()
	buf := &bytes.Buffer{}
	l := newTestLogger(buf)
	l.SetLevel(velocity.LevelInfo)
	sl := slogbridge.NewLogger(l)

	sl.Debug("should be filtered")

	if buf.Len() != 0 {
		t.Errorf("expected no output for debug when logger at info, got: %s", buf.String())
	}

	sl.Info("should appear")
	if !strings.Contains(buf.String(), "should appear") {
		t.Errorf("expected info message in output, got: %s", buf.String())
	}
}

func TestSlogHandler_FieldTypes(t *testing.T) {
	t.Parallel()
	buf := &bytes.Buffer{}
	l := newTestLogger(buf)
	sl := slogbridge.NewLogger(l)

	now := time.Now()
	sl.Info(
		"typed fields",
		slog.String("str", "hello"),
		slog.Int("count", 42),
		slog.Float64("ratio", 3.14),
		slog.Bool("ok", true),
		slog.Time("ts", now),
		slog.Duration("dur", 5*time.Second),
	)

	out := buf.String()
	for _, want := range []string{"str", "hello", "count", "ratio", "ok", "dur"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in output, got: %s", want, out)
		}
	}
}

func TestSlogHandler_Enabled(t *testing.T) {
	t.Parallel()
	l := velocity.New(velocity.WithNop())
	l.SetLevel(velocity.LevelWarn)
	h := slogbridge.NewHandler(l)

	ctx := context.Background()
	if h.Enabled(ctx, slog.LevelDebug) {
		t.Error("expected debug to be disabled at warn level")
	}
	if h.Enabled(ctx, slog.LevelInfo) {
		t.Error("expected info to be disabled at warn level")
	}
	if !h.Enabled(ctx, slog.LevelWarn) {
		t.Error("expected warn to be enabled at warn level")
	}
	if !h.Enabled(ctx, slog.LevelError) {
		t.Error("expected error to be enabled at warn level")
	}
}

func TestSlogHandler_NestedGroups(t *testing.T) {
	t.Parallel()
	buf := &bytes.Buffer{}
	l := newTestLogger(buf)
	sl := slogbridge.NewLogger(l)

	sl = sl.WithGroup("a").WithGroup("b")
	sl.Info("nested", slog.String("key", "val"))

	out := buf.String()
	if !strings.Contains(out, "a.b.key") {
		t.Errorf("expected 'a.b.key' in output, got: %s", out)
	}
}

func TestSlogHandler_EmptyAttr(t *testing.T) {
	t.Parallel()
	buf := &bytes.Buffer{}
	l := newTestLogger(buf)
	h := slogbridge.NewHandler(l)

	// WithAttrs with empty slice should return same handler.
	h2 := h.WithAttrs(nil)
	if h2 != h {
		t.Error("expected same handler for empty attrs")
	}

	// Empty slog.Attr should not panic or produce extra keys.
	// Use Handle directly to avoid loggercheck flagging slog.Attr{} as a bare key-value arg.
	r := slog.NewRecord(time.Now(), slog.LevelInfo, "msg", 0)
	r.AddAttrs(slog.Attr{})
	if err := h.Handle(context.Background(), r); err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "msg") {
		t.Errorf("expected 'msg' in output, got: %s", out)
	}
}

func TestSlogHandler_ConcurrentHandle(t *testing.T) {
	t.Parallel()

	buf := &bytes.Buffer{}
	l := newTestLogger(buf)
	sl := slogbridge.NewLogger(l)

	var wg sync.WaitGroup
	for range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sl.Info("concurrent", slog.String("k", "v"))
		}()
	}
	wg.Wait()
}

// TestSlogHandler_SecureTagsRedacted is a regression test for the bug where
// messages routed through slogbridge bypassed the <secure> tag scanner. When the
// output is untrusted (JSON writer), the tagged content must be redacted.
func TestSlogHandler_SecureTagsRedacted(t *testing.T) {
	t.Parallel()

	var jsonBuf bytes.Buffer
	l := velocity.New(
		velocity.WithConsoleOutput(io.Discard),
		velocity.WithStructuredOutput(&jsonBuf),
	)
	sl := slogbridge.NewLogger(l)

	// The token between the tags must not appear in the JSON output.
	sl.Info("token <secure>supersecret</secure> logged")

	out := jsonBuf.String()
	if strings.Contains(out, "supersecret") {
		t.Errorf("secure tag content leaked into JSON output: %q", out)
	}
	if !strings.Contains(out, "token") {
		t.Errorf("expected message prefix 'token' in output, got: %q", out)
	}
}

// TestSlogHandler_CallerFromRecordPC verifies that when the velocity logger has
// caller capture enabled, the slog record's PC is resolved into Caller/Line fields
// rather than being silently dropped.
func TestSlogHandler_CallerFromRecordPC(t *testing.T) {
	t.Parallel()

	var jsonBuf bytes.Buffer
	l := velocity.New(
		velocity.WithConsoleOutput(io.Discard),
		velocity.WithStructuredOutput(&jsonBuf),
		velocity.WithLevel(velocity.LevelDebug),
		velocity.WithCaller(true),
	)
	sl := slogbridge.NewLogger(l)

	sl.Info("caller via PC")

	out := jsonBuf.String()
	if !strings.Contains(out, `"caller"`) {
		t.Errorf("expected caller field in JSON output, got: %s", out)
	}
	if !strings.Contains(out, `_test.go`) {
		t.Errorf("expected caller to reference a test file, got: %s", out)
	}
}

// TestSlogHandler_CallerNotEmitted_WhenDisabled verifies that caller fields are
// absent when the velocity logger does not have caller capture configured.
func TestSlogHandler_CallerNotEmitted_WhenDisabled(t *testing.T) {
	t.Parallel()

	var jsonBuf bytes.Buffer
	l := velocity.New(
		velocity.WithConsoleOutput(io.Discard),
		velocity.WithStructuredOutput(&jsonBuf),
		velocity.WithLevel(velocity.LevelDebug),
		// caller capture NOT enabled
	)
	sl := slogbridge.NewLogger(l)

	sl.Info("no caller")

	out := jsonBuf.String()
	if strings.Contains(out, `"caller"`) {
		t.Errorf("expected no caller field when AddCaller is disabled, got: %s", out)
	}
}

// TestLogEntry_BaseFieldPrependNoCorruption is a regression test for the field-
// corruption bug where LogEntry prepended base fields in-place, clobbering the
// first len(baseFields) user fields that the original slice alias still pointed at.
// The entry must carry [base=B x=X y=Y z=Z] in that exact order with no loss.
func TestLogEntry_BaseFieldPrependNoCorruption(t *testing.T) {
	t.Parallel()

	var jsonBuf bytes.Buffer
	parent := velocity.New(
		velocity.WithConsoleOutput(io.Discard),
		velocity.WithStructuredOutput(&jsonBuf),
		velocity.WithLevel(velocity.LevelDebug),
	)
	// Child logger has one base field.
	child := parent.With(velocity.String("base", "B"))

	sl := slogbridge.NewLogger(child)

	// Three user fields — more than the single base field — triggers the overwrite.
	sl.Info(
		"corruption check",
		slog.String("x", "X"),
		slog.String("y", "Y"),
		slog.String("z", "Z"),
	)

	out := jsonBuf.String()
	for _, want := range []string{`"base":"B"`, `"x":"X"`, `"y":"Y"`, `"z":"Z"`} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in output, got: %s", want, out)
		}
	}
	// base must come before x (prepend semantics).
	baseIdx := strings.Index(out, `"base"`)
	xIdx := strings.Index(out, `"x"`)
	if baseIdx < 0 || xIdx < 0 || baseIdx > xIdx {
		t.Errorf("base field must appear before x field; output: %s", out)
	}
}

// slogBenchSink is a real io.Writer so the slog bridge's structured
// serialization actually runs. io.Discard (and WithNop) disable Velocity's
// writers entirely — see the root package's bench_sink_test.go.
type slogBenchSink struct {
	bytes  atomic.Int64
	writes atomic.Int64
}

func (s *slogBenchSink) Write(p []byte) (int, error) {
	s.bytes.Add(int64(len(p)))
	s.writes.Add(1)
	return len(p), nil
}

func newSlogJSONBenchmark(b *testing.B) (*slog.Logger, *slogBenchSink) {
	b.Helper()
	sink := &slogBenchSink{}
	l := velocity.New(
		velocity.WithProduction(),
		velocity.WithStructuredOutput(sink),
	)
	b.Cleanup(func() {
		if err := l.Close(); err != nil {
			b.Fatal(err)
		}
	})
	return slogbridge.NewLogger(l), sink
}

func (s *slogBenchSink) report(b *testing.B) {
	if b.N > 0 {
		n := float64(b.N)
		b.ReportMetric(float64(s.bytes.Load())/n, "sinkB/op")
		b.ReportMetric(float64(s.writes.Load())/n, "sinkW/op")
	}
}

// BenchmarkSlogHandler_Info measures slog.Info through the bridge and JSON writer.
func BenchmarkSlogHandler_Info(b *testing.B) {
	sl, sink := newSlogJSONBenchmark(b)

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		sl.Info(
			"benchmark message",
			slog.String("key1", "value1"),
			slog.String("key2", "value2"),
			slog.String("key3", "value3"),
		)
	}
	b.StopTimer()
	sink.report(b)
}

// BenchmarkSlogHandler_LogAttrs measures the typed API with the same JSON payload.
func BenchmarkSlogHandler_LogAttrs(b *testing.B) {
	sl, sink := newSlogJSONBenchmark(b)
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		sl.LogAttrs(
			ctx, slog.LevelInfo,
			"benchmark message",
			slog.String("key1", "value1"),
			slog.String("key2", "value2"),
			slog.String("key3", "value3"),
		)
	}
	b.StopTimer()
	sink.report(b)
}

// BenchmarkSlogHandler_NoOutput keeps the historical WithNop configuration,
// separately labelled: it measures handler conversion and the level gate only,
// never serialization. Do not compare it against BenchmarkSlogHandler_Info.
func BenchmarkSlogHandler_NoOutput(b *testing.B) {
	l := velocity.New(velocity.WithNop())
	sl := slogbridge.NewLogger(l)

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		sl.Info(
			"benchmark message",
			slog.String("key1", "value1"),
			slog.String("key2", "value2"),
			slog.String("key3", "value3"),
		)
	}
}

// BenchmarkSlogHandler_WithAttrs measures a record through a handler that has
// bound attributes, which take the With JSON prefix cache.
func BenchmarkSlogHandler_WithAttrs(b *testing.B) {
	sl, sink := newSlogJSONBenchmark(b)
	sl = sl.With("service", "api", "version", "1.2.3", "region", "ap-southeast-2")

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		sl.Info("benchmark message", slog.String("key1", "value1"))
	}
	b.StopTimer()
	sink.report(b)
}
