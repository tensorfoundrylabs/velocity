package velocity

import (
	"bytes"
	"io"
	"math"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWith_FieldAppearsInOutput(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	parent := newForTesting(&buf)
	child := parent.With(String("svc", "gateway"))

	child.Info("hello")

	out := buf.String()
	if !strings.Contains(out, "gateway") {
		t.Errorf("expected 'gateway' in output, got: %s", out)
	}
}

func TestWith_ChainedFieldsBothAppear(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	parent := newForTesting(&buf)
	child := parent.With(String("a", "alpha")).With(String("b", "beta"))

	child.Info("chained")

	out := buf.String()
	if !strings.Contains(out, "alpha") {
		t.Errorf("expected 'alpha' in output, got: %s", out)
	}
	if !strings.Contains(out, "beta") {
		t.Errorf("expected 'beta' in output, got: %s", out)
	}
}

func TestWith_ParentUnaffected(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	parent := newForTesting(&buf)
	_ = parent.With(String("child_field", "x"))

	buf.Reset()
	parent.Info("parent log")

	out := buf.String()
	if strings.Contains(out, "child_field") {
		t.Errorf("parent log should not contain child fields, got: %s", out)
	}
}

func TestWith_NilLogger_ReturnsNil(t *testing.T) {
	t.Parallel()

	var l *Logger
	child := l.With(String("k", "v"))
	if child != nil {
		t.Error("expected nil for nil.With()")
	}
}

func TestWith_EmptyFields_ReturnsSelf(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	parent := newForTesting(&buf)
	child := parent.With()
	if child != parent {
		t.Error("expected same logger when no fields passed to With()")
	}
}

func TestWith_PreservesParentState(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	parent := newForTesting(&buf)

	// Give the parent a sampler and a base field.
	sampler := NewCountSampler(10, 5)
	parent.sampler = sampler

	withField := parent.With(String("svc", "payments"))

	// Count entries received by the additional writer.
	var count atomic.Int32
	withField.AddWriter("counter", WriterFunc(func(_ *Entry) error {
		count.Add(1)
		return nil
	}))

	// Sampler must be the same instance on the child.
	if withField.sampler != sampler {
		t.Error("expected child sampler to match parent sampler")
	}

	// baseFields must contain the "svc" field.
	found := false
	for _, f := range withField.baseFields {
		if f.Key == "svc" {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected child baseFields to contain 'svc' field")
	}

	withField.Info("test message")

	// Close to flush the async MultiWriter before asserting.
	if err := withField.Close(); err != nil {
		t.Fatalf("close error: %v", err)
	}

	if count.Load() == 0 {
		t.Error("expected additional writer to receive at least one entry")
	}
}

func TestWithComponent_SetsField(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	parent := newForTesting(&buf)
	child := parent.WithComponent("auth")

	child.Info("login")

	out := buf.String()
	if !strings.Contains(out, "auth") {
		t.Errorf("expected 'auth' in output from WithComponent, got: %s", out)
	}
}

func TestWithComponent_ParentUnaffected(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	parent := newForTesting(&buf)
	_ = parent.WithComponent("auth")

	buf.Reset()
	parent.Info("parent log")

	out := buf.String()
	if strings.Contains(out, "auth") {
		t.Errorf("parent log should not contain component field, got: %s", out)
	}
}

func TestWithRequest_SetsField(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	parent := newForTesting(&buf)
	child := parent.WithRequest("req-abc-123")

	child.Info("handling")

	out := buf.String()
	if !strings.Contains(out, "req-abc-123") {
		t.Errorf("expected 'req-abc-123' in output from WithRequest, got: %s", out)
	}
}

func TestWithComponent_NilLogger(t *testing.T) {
	t.Parallel()

	var l *Logger
	// Nil With() returns nil, so nil.WithComponent is safe.
	child := l.WithComponent("x")
	if child != nil {
		t.Error("expected nil for nil.WithComponent()")
	}
}

func TestWithJSONPrefixMatchesOrdinaryEncoding(t *testing.T) {
	t.Parallel()

	const current = "current"
	var cachedOut, uncachedOut bytes.Buffer
	newParent := func(out io.Writer) *Logger {
		return New(WithConsoleOutput(io.Discard), WithStructuredOutput(out), WithFatalHandler(func() {}))
	}
	dynamic := &concreteStringer{val: "initial"}
	payload := []byte("before")
	attrs := map[string]string{"phase": "initial"}
	zone := time.FixedZone("initial", 0)
	base := []Field{
		String("du\"p", "cached\n\x81日本語"),
		Int("int", -7),
		Int64("int64", math.MinInt64),
		Uint64("uint64", math.MaxUint64),
		Float64("float", math.Inf(1)),
		Bool("ok", false),
		Duration("duration", time.Second),
		Time("time", time.Unix(1, 23).In(zone)),
		Stringer("dynamic", dynamic),
		Any("attrs", attrs),
		Bytes("payload", payload),
		Secure("secret", "private"),
		Redacted("redacted"),
		groupItemsField([]GroupItem{{Text: "context item"}}),
		continuationLinesField([]string{"context line"}),
		String("du\"p", "late"),
	}
	newChild := func(parent *Logger) *Logger {
		return parent.With(base[:3]...).With(base[3:]...).Detailed()
	}
	cached := newChild(newParent(&cachedOut))
	uncached := newChild(newParent(&uncachedOut))
	if cached.jsonPrefix.fieldCount != 7 {
		t.Fatalf("cached %d fields, want the 7 leading scalars", cached.jsonPrefix.fieldCount)
	}
	uncached.jsonPrefix = jsonFieldPrefix{}
	base[0].Key = "changed"
	base[0].Type = FieldTypeUnknown
	dynamic.val = current
	copy(payload, "after!")
	attrs["phase"] = current
	*zone = *time.FixedZone(current, 3600)

	for _, tc := range []struct {
		write func(*Logger)
		name  string
	}{
		{name: "plain", write: func(l *Logger) { l.Info("record", String("du\"p", "callsite")) }},
		{name: "adapter", write: func(l *Logger) {
			entry := &Entry{Level: LevelInfo, Message: "record", Fields: []Field{String("du\"p", "adapter")}}
			l.LogEntry(entry)
		}},
		{name: "status", write: func(l *Logger) { l.Status(LevelInfo, StatusOK, "record", Int("callsite", 1)) }},
		{name: "group", write: func(l *Logger) { l.Group(LevelInfo, "record", GroupItem{Text: "item"}) }},
		{name: "continue", write: func(l *Logger) { l.Continue(LevelInfo, "record", "line") }},
		{name: "fatal", write: func(l *Logger) { l.Fatal("record", Int("callsite", 1)) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cachedOut.Reset()
			uncachedOut.Reset()
			tc.write(cached)
			tc.write(uncached)
			got := cachedOut.String()
			want := uncachedOut.String()
			_, gotFields, gotOK := strings.Cut(got, ",")
			_, wantFields, wantOK := strings.Cut(want, ",")
			if !gotOK || !wantOK || gotFields != wantFields {
				t.Fatalf("cached output differs from ordinary output\ncached   %q\nordinary %q", got, want)
			}
			fields := parseJSONLineUseNumber(t, got)
			if fields["dynamic"] != current || fields["payload"] != "YWZ0ZXIh" || fields["secret"] != redactedMark {
				t.Fatalf("dynamic or redacted field changed: %v", fields)
			}
			if !strings.Contains(got, `"attrs":{"phase":"`+current+`"}`) {
				t.Fatalf("mutable Any field changed: %s", got)
			}
			if fields["time"] != "1970-01-01T01:00:01.000000023+01:00" {
				t.Fatalf("time field used a stale zone: %s", got)
			}
			if jsonNumString(t, fields, "uint64") != maxUint64Literal || strings.Count(got, `"du\"p":`) < 2 {
				t.Fatalf("cached integer or duplicate fields changed: %s", got)
			}
		})
	}
}

func TestWithJSONPrefixPreservesLateWriterFields(t *testing.T) {
	t.Parallel()

	var builtIn, trusted, untrusted bytes.Buffer
	parent := newJSONTestLogger(&builtIn)
	child := parent.With(String("service", "api"), Secure("secret", "clear"), Redacted("permanent"))
	parent.AddWriter("trusted", NewJSONWriter(&trusted), WriterTrusted())
	parent.AddWriter("untrusted", NewJSONWriter(&untrusted), WriterRedactionMark("HIDDEN"))
	var custom []Field
	parent.AddWriter("custom", WriterFunc(func(e *Entry) error {
		custom = append(custom, e.Fields...)
		return nil
	}))
	child.Info("record", Int("callsite", 1))
	if err := child.Close(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		out       *bytes.Buffer
		name      string
		secret    string
		permanent string
	}{
		{out: &builtIn, name: "built-in", secret: redactedMark, permanent: redactedMark},
		{out: &trusted, name: "trusted", secret: "clear", permanent: redactedMark},
		{out: &untrusted, name: "untrusted", secret: redactedMark, permanent: "HIDDEN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fields := parseJSONLineUseNumber(t, tc.out.String())
			if fields["service"] != "api" || fields["secret"] != tc.secret || fields["permanent"] != tc.permanent {
				t.Fatalf("unexpected fields: %v", fields)
			}
		})
	}
	if len(custom) != 4 || custom[0].Key != "service" || custom[0].Value() != "api" ||
		custom[1].Value() != "clear" || custom[3].Key != "callsite" || custom[3].Value() != 1 {
		t.Fatalf("custom writer received different fields: %v", custom)
	}
}
