package slogbridge

import (
	"context"
	"log/slog"
	"runtime"
	"strings"
	"time"

	velocity "github.com/tensorfoundrylabs/velocity/v2"
)

// Handler bridges log/slog to a velocity Logger.
type Handler struct {
	logger        *velocity.Logger
	contextFields []ContextFieldsFunc // run in registration order on every record
	prefix        string              // cached dotted prefix from groups, computed once at construction
	attrs         []velocity.Field    // pre-converted from WithAttrs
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

// ContextFieldsFunc extracts fields from ctx for WithContextFields. dst is an
// empty scratch slice owned by the handler: append to it and return the result
// (in the style of strconv.AppendInt), which costs no allocation for the first
// few fields, or return a slice you built yourself, such as a package-level
// one, or nil. Whatever is returned is copied onto the record and never
// modified by the handler, so a slice you own may be returned and shared. Do
// not keep dst, or any slice obtained by appending to it (memoising the result
// of append(dst, ...) included): that storage is pooled, cleared and reused by
// later records once the call returns.
type ContextFieldsFunc func(ctx context.Context, dst []velocity.Field) []velocity.Field

// applyContextFields runs each extractor in order against scratch, an empty
// slice the caller owns, and appends every result onto fields by copying.
// Extractor storage is therefore never adopted, written to or pooled, and the
// outcome cannot depend on the capacity of either slice. scratch and fields may
// be nil or zero-capacity; neither is ever indexed.
func applyContextFields(fields, scratch []velocity.Field, extractors []ContextFieldsFunc, ctx context.Context) []velocity.Field { //nolint:revive // ctx follows the extractor signature
	for _, extract := range extractors {
		fields = append(fields, extract(ctx, scratch[:0])...)
	}
	return fields
}

// WithContextFields returns a handler that also runs extract on each record's
// context. Fields keep their keys regardless of the active slog group and are
// added after WithAttrs fields and before the record's own attributes.
//
// Calls compose: every extractor registered along the handler chain runs, in
// the order registered. A nil extract clears all extractors registered so far.
// ctx is never nil: a nil context passed to Handle becomes
// context.Background(). Extractors may be called concurrently.
func (h *Handler) WithContextFields(extract ContextFieldsFunc) *Handler {
	next := *h
	if extract == nil {
		next.contextFields = nil
		return &next
	}
	// Fresh backing array: handlers derived from a shared parent must not
	// overwrite each other's appended extractor.
	next.contextFields = make([]ContextFieldsFunc, len(h.contextFields)+1)
	copy(next.contextFields, h.contextFields)
	next.contextFields[len(h.contextFields)] = extract
	return &next
}

// Enabled reports whether the handler handles records at the given level.
func (h *Handler) Enabled(_ context.Context, level slog.Level) bool {
	if h.logger == nil {
		return false
	}
	return mapSlogLevel(level) >= h.logger.Level()
}

// Handle converts a slog.Record to a velocity entry and dispatches it.
func (h *Handler) Handle(ctx context.Context, record slog.Record) error {
	if h.logger == nil {
		return nil
	}

	level := mapSlogLevel(record.Level)

	entry := velocity.GetEntry()
	defer entry.Release()

	entry.SetLevel(level)
	entry.SetMessage(record.Message)

	t := record.Time
	if t.IsZero() {
		t = time.Now()
	}
	entry.SetTime(t)

	if len(h.attrs) > 0 {
		entry.WithFields(h.attrs...)
	}

	if len(h.contextFields) > 0 {
		if ctx == nil {
			ctx = context.Background()
		}
		// A pooled, bounded scratch (not entry.Fields) so one-field extractors
		// stay allocation-free and cannot alias the entry's storage.
		scratch := velocity.GetFieldSlice()
		entry.Fields = applyContextFields(entry.Fields, scratch, h.contextFields, ctx)
		velocity.PutFieldSlice(scratch)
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

	h.logger.LogEntry(entry)
	return nil
}

// WithAttrs returns a new handler with the given attributes pre-converted.
func (h *Handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	newAttrs := make([]velocity.Field, 0, len(h.attrs)+len(attrs))
	newAttrs = append(newAttrs, h.attrs...)
	for _, a := range attrs {
		newAttrs = appendAttrFields(newAttrs, h.prefix, a)
	}
	next := *h
	next.attrs = newAttrs
	return &next
}

// WithGroup returns a new handler with the given group name pushed onto the stack.
func (h *Handler) WithGroup(name string) slog.Handler {
	if name == "" {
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
	attr.Value = attr.Value.Resolve()

	if attr.Equal(slog.Attr{}) {
		return fields
	}

	key := prefix + attr.Key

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
