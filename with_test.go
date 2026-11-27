package velocity

import (
	"bytes"
	"io"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"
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
	if got := warmPrefix(cached).fieldCount; got != 7 {
		t.Fatalf("cached %d fields, want the 7 leading scalars", got)
	}
	uncached.jsonPrefix.built.Store(&jsonFieldPrefix{})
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
	// Warm the child past the build threshold so the record below dispatches with
	// a built prefix, which is the state the late writers must not be fooled by.
	for range prefixBuildAfter {
		child.Info("warm")
	}
	if child.jsonPrefix.built.Load() == nil {
		t.Fatal("child prefix not built before the late writers register")
	}
	builtIn.Reset()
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

// A child seeded from an encoded ancestor must produce the same prefix as
// encoding the merged fields from scratch, including when an ancestor stopped
// early at a field that cannot be cached.
func TestWithJSONPrefixSeedMatchesFullEncode(t *testing.T) {
	t.Parallel()

	scalars := []Field{String("a", "1"), Int("b", 2), Bool("c", true)}
	var sinkOut bytes.Buffer
	newRoot := func() *Logger { return New(WithProduction(), WithStructuredOutput(&sinkOut)) }

	cases := []struct {
		name   string
		chain  [][]Field
		warmAt int // chain index whose prefix is built before the next With; -1 for none
	}{
		{"warm parent", [][]Field{scalars[:2], scalars[2:]}, 0},
		{"cold chain", [][]Field{scalars[:1], scalars[1:2], scalars[2:]}, -1},
		{"stopped early", [][]Field{{String("a", "1"), Any("x", map[string]int{"k": 1})}, scalars[2:]}, 0},
		{"early stop cold", [][]Field{{Any("x", 1)}, scalars[:2]}, -1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			l := newRoot()
			var all []Field
			for i, step := range tc.chain {
				l = l.With(step...)
				all = append(all, step...)
				if i == tc.warmAt {
					_ = warmPrefix(l)
				}
			}
			want := l.jsonWriter.encodeFieldPrefix("", 0, all)
			got := warmPrefix(l)
			if got != want {
				t.Fatalf("seeded prefix %+v, want %+v", got, want)
			}
		})
	}
}

func TestWithJSONPrefixConcurrentFirstWrite(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	child := New(WithProduction(), WithStructuredOutput(&out)).With(String("a", "1")).With(Int("b", 2))
	// Stop one write short of the build threshold, then let writers race for the
	// write that builds the cache (and the ones just after it).
	for range prefixBuildAfter - 1 {
		child.Info("warm")
	}
	if child.jsonPrefix.built.Load() != nil {
		t.Fatal("cache built before the threshold")
	}
	const writers = 8
	var wg sync.WaitGroup
	for range writers {
		wg.Add(1)
		go func() { defer wg.Done(); child.Info("hi") }()
	}
	wg.Wait()
	// Read the cache itself: structuredPrefix would rebuild on the fly and pass
	// even if the racing writers never stored a result.
	built := child.jsonPrefix.built.Load()
	if built == nil || built.fieldCount != 2 {
		t.Fatalf("cache after the racing writers = %+v, want 2 cached fields", built)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != prefixBuildAfter-1+writers {
		t.Fatalf("got %d records, want %d", len(lines), prefixBuildAfter-1+writers)
	}
	for _, line := range lines {
		if !strings.Contains(line, `"a":"1","b":2`) {
			t.Fatalf("record lost or reordered its With fields: %s", line)
		}
	}
}

// warmPrefix drives a logger past its allocation-free early writes so the
// prefix cache is built, and returns the cached prefix.
func warmPrefix(l *Logger) jsonFieldPrefix {
	for range prefixBuildAfter - 1 {
		_ = l.structuredPrefix()
	}
	return *l.structuredPrefix()
}

// The first write must reuse the inherited seed as is, and a cold parent must
// hand its own seed to a child. Dropping either pass-down, or ignoring the seed
// on the first write, forces a full re-encode and fails here.
func TestWithJSONPrefixSeeding(t *testing.T) {
	t.Parallel()

	newRoot := func() *Logger { return New(WithProduction(), WithStructuredOutput(ioDiscardSink{})) }
	t.Run("warm grandparent through cold parent", func(t *testing.T) {
		t.Parallel()
		grand := newRoot().With(String("a", "1"), String("b", "2"))
		warm := warmPrefix(grand)
		cold := grand.With(String("c", "3"))
		child := cold.With(String("d", "4"))
		if child.jsonPrefix.seed == nil || child.jsonPrefix.seed.encoded != warm.encoded || child.jsonPrefix.seedLen != 2 {
			t.Fatalf("child seed = %+v len %d, want the grandparent's built prefix over 2 fields",
				child.jsonPrefix.seed, child.jsonPrefix.seedLen)
		}
	})
	t.Run("first write uses the seed without encoding", func(t *testing.T) {
		t.Parallel()
		parent := newRoot().With(String("a", "1"), String("b", "2"))
		warm := warmPrefix(parent)
		child := parent.With(String("c", "3"))
		got := child.structuredPrefix()
		if unsafe.StringData(got.encoded) != unsafe.StringData(warm.encoded) || got.fieldCount != 2 {
			t.Fatalf("first write prefix = %+v, want the parent's seed reused as is", got)
		}
		if built := warmPrefix(child); built.fieldCount != 3 || !strings.HasPrefix(built.encoded, warm.encoded) {
			t.Fatalf("built prefix = %+v, want the seed extended to 3 fields", built)
		}
	})
	t.Run("empty root seed: first write caches nothing", func(t *testing.T) {
		t.Parallel()
		// With on a root inherits the root's shared empty prefix as its seed.
		child := newRoot().With(String("a", "1"))
		if child.jsonPrefix.seed != noPrefix {
			t.Fatal("a child of a root should be seeded with the shared empty prefix")
		}
		if got := child.structuredPrefix(); got.fieldCount != 0 {
			t.Fatalf("first write cached %d fields, want 0", got.fieldCount)
		}
		if built := warmPrefix(child); built.fieldCount != 1 {
			t.Fatalf("built prefix = %+v, want the 1 base field", built)
		}
	})
	t.Run("nil seed: uncached first write, full encode when built", func(t *testing.T) {
		t.Parallel()
		// A zero-value cache has no seed at all, the case a root-seeded child no
		// longer reaches.
		l := &Logger{
			jsonWriter: NewJSONWriter(ioDiscardSink{}),
			baseFields: []Field{String("a", "1"), Int("b", 2)},
		}
		if l.jsonPrefix.seed != nil {
			t.Fatal("test needs a nil seed")
		}
		if got := l.structuredPrefix(); got.fieldCount != 0 {
			t.Fatalf("first write cached %d fields, want 0", got.fieldCount)
		}
		built := warmPrefix(l)
		if built.fieldCount != 2 || built.encoded != `,"a":"1","b":2` {
			t.Fatalf("built prefix = %+v, want both base fields fully encoded", built)
		}
	})
}

// A service logger that only spawns children never writes, so the
// prefixBuildAfter-th child is what builds its prefix; every later child is
// seeded from it.
func TestWithJSONPrefixFanOutBuildsParent(t *testing.T) {
	t.Parallel()

	parent := New(WithProduction(), WithStructuredOutput(ioDiscardSink{})).With(String("service", "api"), Int("shard", 3))
	first := parent.With(String("request_id", "r1"))
	for range prefixBuildAfter - 2 {
		_ = parent.With(String("request_id", "r"))
	}
	if parent.jsonPrefix.built.Load() != nil {
		t.Fatalf("%d children built the parent's prefix, want it deferred to child %d", prefixBuildAfter-1, prefixBuildAfter)
	}
	_ = parent.With(String("request_id", "last"))
	built := parent.jsonPrefix.built.Load()
	if built == nil || built.fieldCount != 2 {
		t.Fatalf("parent prefix after %d children = %+v, want 2 cached fields", prefixBuildAfter, built)
	}
	later := parent.With(String("request_id", "later"))
	if later.jsonPrefix.seed != built || later.jsonPrefix.seedLen != 2 {
		t.Fatal("later child was not seeded from the parent's built prefix")
	}
	if first.jsonPrefix.seed != nil && first.jsonPrefix.seed.fieldCount != 0 {
		t.Fatal("first child predates the parent's prefix and should hold no cached fields")
	}
}

// One With call puts a child unit in the packed counter; the write half must
// still defer the build to write number prefixBuildAfter. Dropping the mask on
// the write count makes one child look like many writes and builds early.
func TestWithJSONPrefixOneChildDoesNotTriggerEarlyBuild(t *testing.T) {
	t.Parallel()

	p := New(WithProduction(), WithStructuredOutput(ioDiscardSink{})).With(String("svc", "api"))
	_ = p.With(String("req", "1"))
	for i := 1; i < prefixBuildAfter; i++ {
		p.Info("x")
		if p.jsonPrefix.built.Load() != nil {
			t.Fatalf("built on write %d, want write %d", i, prefixBuildAfter)
		}
	}
	p.Info("x")
	if p.jsonPrefix.built.Load() == nil {
		t.Fatal("not built on write prefixBuildAfter")
	}
}

// A root has no base fields: its prefix is the shared empty one from
// construction, so its writes take the fast path, and Detailed shares it.
func TestRootLoggerStoresEmptyPrefix(t *testing.T) {
	t.Parallel()

	l := New(WithProduction(), WithStructuredOutput(ioDiscardSink{}))
	if l.jsonPrefix.built.Load() != noPrefix || l.Detailed().jsonPrefix.built.Load() != noPrefix {
		t.Fatal("root and its Detailed child should hold the shared empty prefix")
	}
}
