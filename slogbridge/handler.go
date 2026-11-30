package slogbridge

import (
	"context"
	"log/slog"
	"runtime"
	"strings"
	"sync"
	"time"

	velocity "github.com/tensorfoundrylabs/velocity/v2"
)

// Handler bridges log/slog to a velocity Logger.
type Handler struct {
	logger        *velocity.Logger
	contextFields []ContextFieldsFunc // run in registration order on every record
	prefix        string              // cached dotted prefix from groups, computed once at construction
	bound         *velocity.Logger    // logger.With(WithAttrs fields), so bound attrs hit the JSON prefix cache; nil when none
	groups        []string            // nested group names
}

// NewHandler creates an slog.Handler backed by a velocity Logger.
func NewHandler(logger *velocity.Logger) *Handler {
	return &Handler{logger: logger}
}

// NewLogger creates an *slog.Logger backed by a velocity Logger.
func NewLogger(logger *velocity.Logger) *slog.Logger {
	return slog.New(NewHandler(logger))
}

// FieldSink receives the fields a ContextFieldsFunc extracts. It is a small
// value, passed by value, and is only valid during the one extractor call it
// was passed to. Once that call returns, normally or by panic, Add and AddAll
// are guaranteed no-ops from any goroutine at any time: a retained sink can
// never write into a record that has completed, a later extractor's call or a
// pooled entry. Calls made while the extractor is still running are serialised,
// so a sink may be used from other goroutines during the call, but the order
// of their fields is then up to the caller.
type FieldSink struct {
	state *sinkState
	gen   uint64
}

// sinkState is pooled and serves one extractor call at a time. mu makes the
// validity check and the append one step, so a stale sink used concurrently
// with retirement cannot race with it or reach the entry afterwards. gen
// advances every time a call retires, which is what voids older handles after
// the state is reused. It is uncontended in normal use.
type sinkState struct {
	entry *velocity.Entry
	mu    sync.Mutex
	gen   uint64
}

var sinkStatePool = sync.Pool{New: func() any { return new(sinkState) }}

// begin hands out a handle for entry, valid until end.
func (st *sinkState) begin(entry *velocity.Entry) FieldSink {
	st.mu.Lock()
	st.entry = entry
	gen := st.gen
	st.mu.Unlock()
	return FieldSink{state: st, gen: gen}
}

// end retires the current handle. It must run on every exit from the call,
// including a panic, before the entry can be released.
func (st *sinkState) end() {
	st.mu.Lock()
	st.entry = nil
	st.gen++
	st.mu.Unlock()
}

// Add appends one field to the record.
func (s FieldSink) Add(f velocity.Field) {
	st := s.state
	if st == nil {
		return
	}
	st.mu.Lock()
	if st.gen == s.gen && st.entry != nil {
		st.entry.Fields = append(st.entry.Fields, f)
	}
	st.mu.Unlock()
}

// AddAll appends several fields to the record, in order.
func (s FieldSink) AddAll(fields ...velocity.Field) {
	st := s.state
	if st == nil {
		return
	}
	st.mu.Lock()
	if st.gen == s.gen && st.entry != nil {
		st.entry.Fields = append(st.entry.Fields, fields...)
	}
	st.mu.Unlock()
}

// ContextFieldsFunc extracts fields from ctx for WithContextFields by adding
// them to sink. Fields are copied onto the record as they are added, in order.
// The sink is only valid during the call; the extractor has no slice to keep.
type ContextFieldsFunc func(ctx context.Context, sink FieldSink)

// applyContextFields runs each extractor in order against entry, each with its
// own sink handle retired as that extractor returns. A one-field extractor
// allocates nothing on an entry with spare capacity: the sink is a value over
// pooled state and fields are appended straight to the entry's own storage, so
// the outcome cannot depend on the entry's capacity, which may be nil or zero.
// An entry already at 64 occupied slots grows on append and can allocate per
// record.
func applyContextFields(entry *velocity.Entry, extractors []ContextFieldsFunc, ctx context.Context) { //nolint:revive // ctx follows the extractor signature
	st, _ := sinkStatePool.Get().(*sinkState)
	if st == nil {
		st = new(sinkState)
	}
	for _, extract := range extractors {
		runExtractor(st, entry, extract, ctx)
	}
	sinkStatePool.Put(st)
}

// runExtractor calls one extractor and retires its handle even if it panics, so
// a recovered panic never leaves a live sink pointing at an entry that is about
// to be released. A panicking call also keeps st out of the pool.
func runExtractor(st *sinkState, entry *velocity.Entry, extract ContextFieldsFunc, ctx context.Context) { //nolint:revive // ctx follows the extractor signature
	sink := st.begin(entry)
	defer st.end()
	extract(ctx, sink)
}

// WithContextFields returns a handler that also runs extract on each record's
// context. Fields keep their keys regardless of the active slog group and are
// added after WithAttrs fields and before the record's own attributes.
//
// Calls compose: every extractor registered along the handler chain runs, in
// the order registered. A nil extract is a no-op, as with WithAttrs(nil).
// ctx is never nil: a nil context passed to Handle becomes
// context.Background(). Extractors may be called concurrently.
func (h *Handler) WithContextFields(extract ContextFieldsFunc) *Handler {
	if h == nil || extract == nil {
		return h
	}
	next := *h
	// Fresh backing array: handlers derived from a shared parent must not
	// overwrite each other's appended extractor.
	next.contextFields = make([]ContextFieldsFunc, len(h.contextFields)+1)
	copy(next.contextFields, h.contextFields)
	next.contextFields[len(h.contextFields)] = extract
	return &next
}

// Enabled reports whether the handler handles records at the given level.
func (h *Handler) Enabled(_ context.Context, level slog.Level) bool {
	if h == nil || h.logger == nil {
		return false
	}
	return mapSlogLevel(level) >= h.logger.Level()
}

// Handle converts a slog.Record to a velocity entry and dispatches it.
func (h *Handler) Handle(ctx context.Context, record slog.Record) error {
	if h == nil || h.logger == nil {
		return nil
	}

	level := mapSlogLevel(record.Level)

	// The bound child (see WithAttrs) is pinned at LevelDebug, so the level gate
	// lives here and tracks the backing logger's SetLevel per record. It is the
	// same comparison LogEntry would make, done before the entry is built.
	if level < h.logger.Level() {
		return nil
	}

	entry := velocity.GetEntry()
	defer entry.Release()

	entry.SetLevel(level)
	entry.SetMessage(record.Message)

	t := record.Time
	if t.IsZero() {
		t = time.Now()
	}
	entry.SetTime(t)

	if len(h.contextFields) > 0 {
		if ctx == nil {
			ctx = context.Background()
		}
		applyContextFields(entry, h.contextFields, ctx)
	}

	if record.NumAttrs() > 0 {
		// Pre-grow to avoid repeated slice growth in the common case.
		entry.Fields = growFields(entry.Fields, record.NumAttrs())
		prefix := h.prefix
		record.Attrs(func(a slog.Attr) bool {
			appendAttrToEntry(entry, prefix, a)
			return true
		})
	}

	// Resolve the slog record's program counter into caller information when the
	// velocity logger has caller capture enabled. Without this, slog-sourced entries
	// always show an empty Caller field even though slog itself preserves the PC.
	if record.PC != 0 && h.logger.CallerEnabled() {
		frames := runtime.CallersFrames([]uintptr{record.PC})
		f, _ := frames.Next()
		if f.File != "" {
			// Trim to just the base filename, matching captureCaller's behaviour.
			shortFile := f.File
			for i := len(f.File) - 1; i >= 0; i-- {
				if f.File[i] == '/' || f.File[i] == '\\' {
					shortFile = f.File[i+1:]
					break
				}
			}
			entry.Caller = shortFile
			entry.Line = f.Line
			entry.Function = f.Function
		}
	}

	dest := h.logger
	if h.bound != nil {
		dest = h.bound
	}
	dest.LogEntry(entry)
	return nil
}

// WithAttrs returns a new handler with the given attributes pre-converted and
// bound to a child logger. Going through Logger.With lets the JSON writer
// pre-encode the bound fields once instead of re-encoding them per record.
func (h *Handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if h == nil || len(attrs) == 0 {
		return h
	}
	var fields []velocity.Field
	for _, a := range attrs {
		fields = appendAttrFields(fields, h.prefix, a)
	}
	next := *h
	if len(fields) == 0 || h.logger == nil {
		return &next
	}
	base := h.bound
	if base == nil {
		base = h.logger
	}
	next.bound = base.With(fields...)
	// With snapshots the parent's level. Handle gates on the backing logger's
	// live level instead, so the child must never reject a record itself.
	next.bound.SetLevel(velocity.LevelDebug)
	return &next
}

// WithGroup returns a new handler with the given group name pushed onto the stack.
func (h *Handler) WithGroup(name string) slog.Handler {
	if h == nil || name == "" {
		return h
	}
	newGroups := make([]string, len(h.groups)+1)
	copy(newGroups, h.groups)
	newGroups[len(h.groups)] = name
	next := *h
	next.groups = newGroups
	next.prefix = strings.Join(newGroups, ".") + "."
	return &next
}

// slog has no fatal level. Treat anything at or above error+4 as fatal.
const slogLevelFatal = slog.LevelError + 4

func mapSlogLevel(l slog.Level) velocity.Level {
	switch {
	case l < slog.LevelInfo:
		return velocity.LevelDebug
	case l < slog.LevelWarn:
		return velocity.LevelInfo
	case l < slog.LevelError:
		return velocity.LevelWarn
	case l < slogLevelFatal:
		return velocity.LevelError
	default:
		return velocity.LevelFatal
	}
}

// growFields ensures the slice has room for n more elements without repeated growth.
func growFields(fields []velocity.Field, n int) []velocity.Field {
	if cap(fields)-len(fields) >= n {
		return fields
	}
	grown := make([]velocity.Field, len(fields), len(fields)+n)
	copy(grown, fields)
	return grown
}

// appendAttrFields appends velocity Fields for a slog.Attr to the given slice.
func appendAttrFields(fields []velocity.Field, prefix string, attr slog.Attr) []velocity.Field {
	// Resolve is only needed (and only does work) for LogValuers; the common
	// kinds skip the call entirely.
	if attr.Value.Kind() == slog.KindLogValuer {
		attr.Value = attr.Value.Resolve()
	}

	// Equivalent to attr.Equal(slog.Attr{}) without building the zero Attr: an
	// empty key and a nil Any value.
	if attr.Key == "" && attr.Value.Kind() == slog.KindAny && attr.Value.Any() == nil {
		return fields
	}

	// Most records have no group prefix; avoid the concatenation call then.
	key := attr.Key
	if prefix != "" {
		key = prefix + attr.Key
	}

	switch attr.Value.Kind() {
	case slog.KindString:
		return append(fields, velocity.String(key, attr.Value.String()))
	case slog.KindInt64:
		return append(fields, velocity.Int64(key, attr.Value.Int64()))
	case slog.KindUint64:
		return append(fields, velocity.Uint64(key, attr.Value.Uint64()))
	case slog.KindFloat64:
		return append(fields, velocity.Float64(key, attr.Value.Float64()))
	case slog.KindBool:
		return append(fields, velocity.Bool(key, attr.Value.Bool()))
	case slog.KindTime:
		return append(fields, velocity.Time(key, attr.Value.Time()))
	case slog.KindDuration:
		return append(fields, velocity.Duration(key, attr.Value.Duration()))
	case slog.KindGroup:
		groupAttrs := attr.Value.Group()
		// Unnamed groups flatten their attrs into the current prefix.
		groupPrefix := key + "."
		if attr.Key == "" {
			groupPrefix = prefix
		}
		for _, ga := range groupAttrs {
			fields = appendAttrFields(fields, groupPrefix, ga)
		}
		return fields
	case slog.KindAny, slog.KindLogValuer:
		return append(fields, velocity.Any(key, attr.Value.Any()))
	}
	return fields
}

// appendAttrToEntry converts a slog.Attr and appends it directly to an entry's fields.
func appendAttrToEntry(entry *velocity.Entry, prefix string, attr slog.Attr) {
	entry.Fields = appendAttrFields(entry.Fields, prefix, attr)
}
