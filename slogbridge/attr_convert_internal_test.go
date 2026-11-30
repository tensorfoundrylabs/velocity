package slogbridge

import (
	"bytes"
	"errors"
	"log/slog"
	"testing"
	"time"

	velocity "github.com/tensorfoundrylabs/velocity/v2"
)

// legacyAppendAttrFields is the conversion as it was before the fast path:
// unconditional Resolve, Attr.Equal against a zero Attr and an unconditional key
// concatenation. It is the reference the fast path must match field for field.
func legacyAppendAttrFields(fields []velocity.Field, prefix string, attr slog.Attr) []velocity.Field {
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
		groupPrefix := key + "."
		if attr.Key == "" {
			groupPrefix = prefix
		}
		for _, ga := range attr.Value.Group() {
			fields = legacyAppendAttrFields(fields, groupPrefix, ga)
		}
		return fields
	case slog.KindAny, slog.KindLogValuer:
		return append(fields, velocity.Any(key, attr.Value.Any()))
	}
	return fields
}

type lazyAttr struct{ v slog.Value }

func (l lazyAttr) LogValue() slog.Value { return l.v }

type nilValuer struct{}

func (nilValuer) LogValue() slog.Value { return slog.Value{} }

// renderFields writes the fields through a real JSON writer so the comparison
// covers keys, kinds and values without depending on Field internals.
func renderFields(t *testing.T, fields []velocity.Field) string {
	t.Helper()
	var buf bytes.Buffer
	l := velocity.New(velocity.WithProduction(), velocity.WithStructuredOutput(&buf), velocity.WithLevels(velocity.LevelDebug))
	e := velocity.GetEntry()
	e.SetLevel(velocity.LevelInfo)
	e.SetMessage("m")
	e.SetTime(time.Unix(1, 0).UTC())
	e.Fields = append(e.Fields, fields...)
	l.LogEntry(e)
	e.Release()
	if err := l.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	return buf.String()
}

func TestAppendAttrFields_MatchesLegacyConversion(t *testing.T) {
	t.Parallel()

	var nilErr error
	attrs := []slog.Attr{
		{},
		{Key: "", Value: slog.StringValue("emptykey")},
		{Key: "k", Value: slog.Value{}},
		slog.Any("", nil),
		slog.Any("nilany", nil),
		slog.Any("typednil", (*int)(nil)),
		slog.Any("nilerr", nilErr),
		slog.String("s", "v"),
		slog.Int64("i", -1),
		slog.Uint64("u", 2),
		slog.Float64("f", 0.5),
		slog.Bool("b", false),
		slog.Time("t", time.Date(2020, 2, 3, 4, 5, 6, 7, time.UTC)),
		slog.Duration("d", time.Second),
		slog.Any("err", errors.New("x")),
		slog.Any("map", map[string]int{"a": 1}),
		slog.Group("empty"),
		slog.Group("", slog.Int("inl", 1), slog.Group("deep", slog.Int("z", 2))),
		slog.Any("g", slog.GroupValue(slog.Int("a", 1), slog.Attr{}, slog.Group("h", slog.String("b", "c")))),
		slog.Any("", errors.New("emptykey-any")),
		slog.Any("lv", lazyAttr{slog.StringValue("r")}),
		slog.Any("lvg", lazyAttr{slog.GroupValue(slog.Int("p", 1))}),
		slog.Any("lvl", lazyAttr{slog.AnyValue(lazyAttr{slog.IntValue(3)})}),
		slog.Any("lvnil", nilValuer{}),
		slog.Any("", lazyAttr{slog.StringValue("emptykeyvaluer")}),
		slog.Any("lvempty", lazyAttr{slog.GroupValue()}),
	}
	for _, prefix := range []string{"", "g.", "a.b."} {
		for i, a := range attrs {
			want := renderFields(t, legacyAppendAttrFields(nil, prefix, a))
			got := renderFields(t, appendAttrFields(nil, prefix, a))
			if got != want {
				t.Errorf("attr %d (%q) prefix %q:\n got: %swant: %s", i, a.Key, prefix, got, want)
			}
		}
	}
}
