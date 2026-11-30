package velocity

import (
	"context"
	"sync"
	"sync/atomic"
)

type (
	contextKey       struct{}
	contextFieldsKey struct{}
)

// nopLoggerOnce ensures the singleton nop logger is constructed exactly once.
// Returning the same instance for every FromContext cache-miss avoids allocating
// a new Logger + config on every undecorated context traversal.
var (
	nopLoggerOnce     sync.Once
	nopLoggerInstance *Logger
)

func getNopLogger() *Logger {
	nopLoggerOnce.Do(func() {
		nopLoggerInstance = New(WithNop())
	})
	return nopLoggerInstance
}

// NewContext returns a new context carrying the logger.
//
// When ctx already carries ContextWithFields fields and a different logger,
// the new context gets its own derived-child cache. Storing the logger ctx
// already carries keeps sharing the ancestor's, so the child (and any SetLevel
// made on it) is unchanged. The fields are inherited, but the cache slot is a
// single pair, so sharing the ancestor's would let two sibling contexts
// carrying different loggers evict each other on every FromContext (losing
// SetLevel persistence on the child) and leave the ancestor's slot holding the
// sibling's logger for as long as the ancestor lives.
func NewContext(ctx context.Context, l *Logger) context.Context {
	// No inherited fields is the common case and needs one chain walk, not
	// three: the previous logger only matters when there are fields to rebind.
	cf, _ := ctx.Value(contextFieldsKey{}).(*ctxFields)
	if cf == nil || len(cf.fields) == 0 {
		return context.WithValue(ctx, contextKey{}, l)
	}
	prev, _ := ctx.Value(contextKey{}).(*Logger)
	ctx = context.WithValue(ctx, contextKey{}, l)
	if prev != l {
		ctx = context.WithValue(ctx, contextFieldsKey{}, &ctxFields{fields: cf.fields})
	}
	return ctx
}

// FromContext retrieves the logger from ctx.
// If ctx carries additional fields via ContextWithFields, the returned logger
// is a child carrying them (see With). The child is derived once per context
// value and reused, so repeated calls on the same ctx return the same *Logger
// and its JSON prefix cache warms. A SetLevel on that child therefore persists
// for the context, and for every context derived from it with WithCancel,
// WithTimeout or WithValue, which carry the same fields and share the child; it
// is re-derived only if the stored logger is replaced or its level changes.
// Each ContextWithFields call starts its own child, so two such calls never
// share one.
// Returns a singleton nop logger if no logger is stored - never returns nil.
func FromContext(ctx context.Context) *Logger {
	l, ok := ctx.Value(contextKey{}).(*Logger)
	if !ok || l == nil {
		return getNopLogger()
	}
	cf, ok := ctx.Value(contextFieldsKey{}).(*ctxFields)
	if !ok || cf == nil || len(cf.fields) == 0 {
		return l
	}
	lvl := l.Level()
	c := cf.cached.Load()
	if c.matches(l, lvl) {
		return c.child
	}
	if fromContextBuildHook != nil {
		fromContextBuildHook(l)
	}
	child := l.With(cf.fields...)
	// With snapshots the parent's level itself, so a SetLevel landing after the
	// read above would leave lvl describing a different level than the child
	// carries. Key the record on what the child was actually built with, or a
	// later parent return to lvl would match a child at the transient level.
	lvl = child.Level()
	next := &ctxChild{parent: l, child: child, level: lvl}
	// Racing callers may each build a child; the CAS makes them agree on one.
	// If a different pair won (another parent, or a newer level), ours is
	// still correct for this call and is returned unshared.
	if !cf.cached.CompareAndSwap(c, next) {
		if w := cf.cached.Load(); w.matches(l, lvl) {
			return w.child
		}
	}
	return next.child
}

// fromContextBuildHook is a test seam: nil in production, and only consulted
// on the derive path, never on a cache hit. It lets a test land a parent
// SetLevel between FromContext's level read and With's snapshot.
var fromContextBuildHook func(parent *Logger)

// ctxFields is what ContextWithFields stores: the merged fields plus the child
// logger derived from them, cached so repeated FromContext calls share it.
type ctxFields struct {
	cached atomic.Pointer[ctxChild]
	fields []Field
}

// ctxChild is immutable once published. parent and level identify the inputs
// the child was derived from: With snapshots the parent's level, and the
// parent stored in the context can be replaced by NewContext.
type ctxChild struct {
	parent *Logger
	child  *Logger
	level  Level
}

func (c *ctxChild) matches(parent *Logger, level Level) bool {
	return c != nil && c.parent == parent && c.level == level
}

// ContextWithFields returns a new context with additional fields that will be
// prepended to any logger retrieved via FromContext. Fields accumulate across
// middleware layers.
func ContextWithFields(ctx context.Context, fields ...Field) context.Context {
	if len(fields) == 0 {
		return ctx
	}
	var existing []Field
	if cf, _ := ctx.Value(contextFieldsKey{}).(*ctxFields); cf != nil {
		existing = cf.fields
	}
	merged := make([]Field, len(existing)+len(fields))
	copy(merged, existing)
	copy(merged[len(existing):], fields)
	return context.WithValue(ctx, contextFieldsKey{}, &ctxFields{fields: merged})
}
