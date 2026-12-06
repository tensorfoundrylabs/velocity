package velocity

import (
	"bytes"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"unsafe"
)

func TestStringFieldKeepsBackingData(t *testing.T) {
	t.Parallel()

	// The original layout stored a pointer to the string header and used a
	// separate integer slot for scalars. Keep its footprint across architectures.
	const originalWidth = unsafe.Sizeof(struct {
		value unsafe.Pointer
		key   string
		num   int64
		kind  FieldType
	}{})
	if width := unsafe.Sizeof(Field{}); width != originalWidth {
		t.Fatalf("Field width is %d bytes, want %d", width, originalWidth)
	}

	const suffix = "value\x81日本語"
	newField := func() Field {
		value := strings.Repeat("x", 1024) + suffix
		return String("original", value[1024:])
	}
	field := newField()
	field.Key = "renamed"
	runtime.GC()

	for _, tc := range []struct {
		value string
		field Field
	}{
		{value: suffix, field: field},
		{value: "", field: String("empty", "")},
	} {
		if got := tc.field.Value(); got != tc.value {
			t.Errorf("Value() = %q, want %q", got, tc.value)
		}
		if got := FieldValueToString(tc.field); got != tc.value {
			t.Errorf("FieldValueToString() = %q, want %q", got, tc.value)
		}
		var buf bytes.Buffer
		tc.field.writeFormatted(&buf)
		if got := buf.String(); got != tc.value {
			t.Errorf("writeFormatted() wrote %q, want %q", got, tc.value)
		}
	}
}

// concreteError is a concrete type implementing error, used to create typed nils.
type concreteError struct{ msg string }

func (e *concreteError) Error() string { return e.msg }

// concreteStringer is a concrete type implementing fmt.Stringer, used to create typed nils.
type concreteStringer struct{ val string }

func (s *concreteStringer) String() string { return s.val }

func TestError_TypedNil(t *testing.T) {
	var err *concreteError

	f := Error("err", err)

	if f.Type != FieldTypeString {
		t.Errorf("expected FieldTypeString for typed nil, got %v", f.Type)
	}

	var buf bytes.Buffer
	f.writeFormatted(&buf)

	if got := buf.String(); got != "<nil>" {
		t.Errorf("expected <nil>, got %q", got)
	}
}

func TestStringer_TypedNil(t *testing.T) {
	var s *concreteStringer

	f := Stringer("s", s)

	if f.Type != FieldTypeString {
		t.Errorf("expected FieldTypeString for typed nil, got %v", f.Type)
	}

	var buf bytes.Buffer
	f.writeFormatted(&buf)

	if got := buf.String(); got != "<nil>" {
		t.Errorf("expected <nil>, got %q", got)
	}
}

func TestError_TypedNilError(t *testing.T) {
	var err *concreteError

	// Error() must detect the typed nil and return a String field, not a dangling pointer.
	f := Error("err", err)

	if f.Type != FieldTypeString {
		t.Errorf("expected FieldTypeString for typed nil via Error(), got %v", f.Type)
	}
}

func TestStringer_TypedNilStringer(t *testing.T) {
	var s *concreteStringer

	// Stringer() must detect the typed nil and return a String field.
	f := Stringer("s", fmt.Stringer(s))

	if f.Type != FieldTypeString {
		t.Errorf("expected FieldTypeString for typed nil stringer via Stringer(), got %v", f.Type)
	}
}
