package velocity

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
)

func ctxJSONLogger(buf *bytes.Buffer) *Logger {
	cfg := defaultConfig()
	cfg.ConsoleOutput = nil
	cfg.StructuredOutput = buf
	cfg.StructuredLevel = LevelDebug
	return newFromConfig(cfg)
}

func TestFromContext_ReusesDerivedChild(t *testing.T) {
	t.Parallel()
	parent := ctxJSONLogger(&bytes.Buffer{})
	ctx := ContextWithFields(NewContext(context.Background(), parent), String("req", "r1"))

	first := FromContext(ctx)
	if first == parent {
		t.Fatal("expected a derived child, got the parent")
	}
	if again := FromContext(ctx); again != first {
		t.Error("second FromContext on the same ctx returned a different logger")
	}
	// A context derived without new fields shares the same fields, so it shares the child.
	type k struct{}
	if derived := FromContext(context.WithValue(ctx, k{}, 1)); derived != first {
		t.Error("derived context did not reuse the child")
	}
}

// Each ContextWithFields call starts its own cache: two contexts with equal
// fields, or one extended from the other, never share a child.
func TestFromContext_ChildNeverSharedAcrossContexts(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	parent := ctxJSONLogger(&buf)
	base := NewContext(context.Background(), parent)
	a := ContextWithFields(base, String("req", "a"))
	b := ContextWithFields(base, String("req", "b"))
	ext := ContextWithFields(a, String("extra", "x"))

	la, lb, le := FromContext(a), FromContext(b), FromContext(ext)
	if la == lb || la == le || lb == le {
		t.Fatal("distinct contexts share a child logger")
	}
	la.Info("m")
	lb.Info("m")
	le.Info("m")
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 3 ||
		!strings.Contains(lines[0], `"req":"a"`) || strings.Contains(lines[0], `"b"`) ||
		!strings.Contains(lines[1], `"req":"b"`) ||
		!strings.Contains(lines[2], `"req":"a"`) || !strings.Contains(lines[2], `"extra":"x"`) {
		t.Errorf("fields leaked between contexts:\n%s", buf.String())
	}
}

// The cached child must track the logger stored in the context and its level,
// as the uncached derivation did on every call.
func TestFromContext_RederivesWhenParentOrLevelChanges(t *testing.T) {
	t.Parallel()
	var bufA, bufB bytes.Buffer
	pa, pb := ctxJSONLogger(&bufA), ctxJSONLogger(&bufB)
	ctx := ContextWithFields(NewContext(context.Background(), pa), String("req", "r"))

	ca := FromContext(ctx)
	cb := FromContext(NewContext(ctx, pb))
	if cb == ca {
		t.Fatal("replacing the stored logger kept the old child")
	}
	cb.Info("to-b")
	if bufA.Len() != 0 || !strings.Contains(bufB.String(), `"req":"r"`) {
		t.Errorf("child written to the wrong logger: a=%q b=%q", bufA.String(), bufB.String())
	}
	if again := FromContext(ctx); again == nil || again.baseFields == nil {
		t.Fatal("original context lost its child")
	}

	pa.SetLevel(LevelError)
	lowered := FromContext(ctx)
	lowered.Info("dropped")
	if bufA.Len() != 0 {
		t.Errorf("child kept a stale level: %q", bufA.String())
	}
	if lowered.Level() != LevelError {
		t.Errorf("child level %v, want %v", lowered.Level(), LevelError)
	}
}

// The documented behaviour change: a SetLevel on the returned logger sticks for
// that context.
func TestFromContext_SetLevelOnChildPersists(t *testing.T) {
	t.Parallel()
	parent := ctxJSONLogger(&bytes.Buffer{})
	ctx := ContextWithFields(NewContext(context.Background(), parent), String("req", "r"))
	FromContext(ctx).SetLevel(LevelError)
	if got := FromContext(ctx).Level(); got != LevelError {
		t.Errorf("level %v, want %v", got, LevelError)
	}
	if parent.Level() != LevelDebug {
		t.Error("SetLevel on the child reached the parent")
	}
}

func TestFromContext_NoFieldsAndNilSafety(t *testing.T) {
	t.Parallel()
	parent := ctxJSONLogger(&bytes.Buffer{})
	if got := FromContext(NewContext(context.Background(), parent)); got != parent {
		t.Error("no fields: expected the stored logger")
	}
	if FromContext(context.Background()) == nil {
		t.Error("empty context returned nil")
	}
	if FromContext(NewContext(context.Background(), nil)) == nil {
		t.Error("nil logger returned nil")
	}
	// Fields without a logger fall back to the nop logger.
	if FromContext(ContextWithFields(context.Background(), String("a", "b"))) == nil {
		t.Error("fields without a logger returned nil")
	}
}

// Concurrent first calls on one context may each derive a child, but they must
// agree on one afterwards and never return a logger missing the fields (-race).
func TestFromContext_ConcurrentCallsAgree(t *testing.T) {
	t.Parallel()
	for range 50 {
		var buf bytes.Buffer
		parent := ctxJSONLogger(&buf)
		ctx := ContextWithFields(NewContext(context.Background(), parent), String("req", "r"))
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				l := FromContext(ctx)
				if l == parent || len(l.baseFields) != 1 {
					t.Error("goroutine got a logger without the context fields")
				}
			}()
		}
		wg.Wait()
		a := FromContext(ctx)
		if b := FromContext(ctx); a != b {
			t.Fatal("FromContext still unstable after the race settled")
		}
	}
}

// A parent SetLevel landing between FromContext's level read and With's
// snapshot must not leave a child at the transient level keyed as the
// original one. Not parallel: it installs the package-level test seam, and
// parallel tests only start once the serial ones have finished.
func TestFromContext_LevelChangeDuringDeriveDoesNotGoStale(t *testing.T) {
	parent := New(WithNop(), WithLevel(LevelInfo))
	ctx := ContextWithFields(NewContext(context.Background(), parent), String("k", "v"))

	fired := false
	fromContextBuildHook = func(l *Logger) {
		if l == parent && !fired {
			fired = true
			l.SetLevel(LevelWarn)
		}
	}
	defer func() { fromContextBuildHook = nil }()

	_ = FromContext(ctx)
	parent.SetLevel(LevelInfo)
	if got := FromContext(ctx).Level(); got != LevelInfo {
		t.Fatalf("cached child level %v, parent %v", got, parent.Level())
	}
}

// A NewContext sibling over inherited fields must not share the ancestor's
// cache slot: the original child keeps its identity (and so its SetLevel), and
// the ancestor's slot never ends up holding the sibling's logger.
func TestNewContext_SiblingDoesNotShareChildCache(t *testing.T) {
	t.Parallel()
	parent := ctxJSONLogger(&bytes.Buffer{})
	other := ctxJSONLogger(&bytes.Buffer{})
	ctx := ContextWithFields(NewContext(context.Background(), parent), String("req", "r1"))

	child := FromContext(ctx)
	child.SetLevel(LevelWarn)
	sibChild := FromContext(NewContext(ctx, other))

	if sibChild == child {
		t.Fatal("sibling returned the original context's child")
	}
	if again := FromContext(ctx); again != child {
		t.Error("original child was evicted by a sibling FromContext")
	}
	if child.Level() != LevelWarn {
		t.Errorf("original child level = %v, want warn", child.Level())
	}
	cf, _ := ctx.Value(contextFieldsKey{}).(*ctxFields)
	if got := cf.cached.Load(); got.parent == other {
		t.Error("ancestor cache retains the sibling's logger")
	}
}

// valueCountCtx counts Value lookups that reach it, so a test can see how many
// times a call walked the parent chain.
type valueCountCtx struct {
	context.Context
	n *int
}

func (c valueCountCtx) Value(key any) any {
	*c.n++
	return c.Context.Value(key)
}

// NewContext on a context with no inherited fields (the common case: a request
// context getting its logger) must walk the chain once, for the fields, and
// return. Looking up the previous logger first made every call walk it twice.
// Counted lookups rather than time, so it holds on any machine.
func TestNewContext_NoFieldsWalksTheChainOnce(t *testing.T) {
	t.Parallel()
	var n int
	base := valueCountCtx{Context: NewContext(context.Background(), ctxJSONLogger(&bytes.Buffer{})), n: &n}
	l := ctxJSONLogger(&bytes.Buffer{})

	got := NewContext(base, l)
	if n != 1 {
		t.Errorf("NewContext walked the chain %d times, want 1", n)
	}
	if FromContext(got) != l {
		t.Error("the new context does not carry the logger")
	}
}

// Storing the logger a context already carries changes nothing, so the derived
// child keeps its identity and its SetLevel, with and without an intermediate
// context in between.
func TestNewContext_SameLoggerKeepsChild(t *testing.T) {
	t.Parallel()
	parent := ctxJSONLogger(&bytes.Buffer{})
	ctx := ContextWithFields(NewContext(context.Background(), parent), String("req", "r1"))

	child := FromContext(ctx)
	child.SetLevel(LevelOff)
	derivedCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	for name, c := range map[string]context.Context{
		"direct":  NewContext(ctx, parent),
		"derived": NewContext(derivedCtx, parent),
	} {
		if got := FromContext(c); got != child || got.Level() != LevelOff {
			t.Errorf("%s: same-logger NewContext gave child %p level %v, want %p level off", name, got, got.Level(), child)
		}
	}
}
