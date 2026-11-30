package velocity

import (
	"bytes"
	"math/rand/v2"
	"testing"
	"unicode/utf8"
)

// referenceWriteJSONString is writeJSONString as it was before the table-driven
// run scan, kept verbatim as the oracle for the byte-identical comparison.
func referenceWriteJSONString(buf *BytesBuffer, s string) {
	_ = buf.WriteByte('"')

	for i := 0; i < len(s); {
		c := s[i]

		// Multibyte sequences are decoded so malformed UTF-8 never reaches the
		// stream raw: each undecodable byte becomes one \ufffd escape, matching
		// encoding/json, which keeps the output valid UTF-8 for strict
		// consumers. Valid runes are written through as their original bytes
		// (U+2028 stays unescaped; it is legal raw in a JSON string).
		if c >= utf8.RuneSelf {
			r, size := utf8.DecodeRuneInString(s[i:])
			if r == utf8.RuneError && size == 1 {
				buf.WriteString(`\ufffd`)
				i++
			} else {
				buf.WriteString(s[i : i+size])
				i += size
			}
			continue
		}

		// Plain printable ASCII is copied as one run rather than byte-by-byte;
		// the scan costs less than the per-byte WriteByte calls it replaces.
		if c >= 0x20 && c != '"' && c != '\\' {
			j := i + 1
			for j < len(s) {
				d := s[j]
				if d < 0x20 || d >= utf8.RuneSelf || d == '"' || d == '\\' {
					break
				}
				j++
			}
			buf.WriteString(s[i:j])
			i = j
			continue
		}

		switch c {
		case '"':
			buf.WriteString(`\"`)
		case '\\':
			buf.WriteString(`\\`)
		case '\n':
			buf.WriteString(`\n`)
		case '\r':
			buf.WriteString(`\r`)
		case '\t':
			buf.WriteString(`\t`)
		case '\b':
			buf.WriteString(`\b`)
		case '\f':
			buf.WriteString(`\f`)
		default:
			// Only control bytes reach the default: quote and backslash are
			// cases above, and printable ASCII took the run path.
			// Inline the \uXXXX escape using a stack buffer to avoid the fmt.Fprintf
			// allocation and the intermediate string that fmt.Sprintf would produce.
			var seq [6]byte
			seq[0] = '\\'
			seq[1] = 'u'
			seq[2] = '0'
			seq[3] = '0'
			seq[4] = jsonHexDigits[c>>4]
			seq[5] = jsonHexDigits[c&0x0f]
			_, _ = buf.Write(seq[:])
		}
		i++
	}

	_ = buf.WriteByte('"')
}

func jsonStringBoth(t testing.TB, s string) {
	t.Helper()
	var got, want bytes.Buffer
	(&JSONWriter{}).writeJSONString(NewBytesBuffer(&got), s)
	referenceWriteJSONString(NewBytesBuffer(&want), s)
	if !bytes.Equal(got.Bytes(), want.Bytes()) {
		t.Fatalf("input %q (% x):\n got  %q\n want %q", s, s, got.Bytes(), want.Bytes())
	}
}

// Every byte value alone, between plain text, at the start and end of a run,
// and doubled: covers each table entry in each position the scan can meet it.
func TestWriteJSONString_EveryByteMatchesReference(t *testing.T) {
	t.Parallel()

	for b := range 256 {
		c := string([]byte{byte(b)})
		for _, s := range []string{c, c + c, "a" + c, c + "a", "ab" + c + "cd", "abc" + c + c + "de", c + "\xff" + c, "\xe2\x80" + c} {
			jsonStringBoth(t, s)
		}
	}
	// Every pair, which catches a table entry that only misbehaves after
	// another class of byte (a multibyte lead followed by anything).
	for a := range 256 {
		for b := range 256 {
			jsonStringBoth(t, string([]byte{byte(a), byte(b)}))
			jsonStringBoth(t, "x"+string([]byte{byte(a), byte(b)})+"y")
		}
	}
}

func TestWriteJSONString_NamedCases(t *testing.T) {
	t.Parallel()

	for _, s := range []string{
		"", "plain ascii text, nothing to escape", `quote " and backslash \`,
		"<script>alert(1)&amp;</script>", "\x7f del", "tab\tnl\ncr\rbs\bff\f", "\x00\x01\x1f",
		"\u2028 line sep \u2029 para sep", "caf\u00e9 \U0001F600 \u4e16\u754c",
		"bad \xff utf8 \xc3 truncated \xe2\x82", "\xed\xa0\x80 surrogate", "\xf4\x90\x80\x80 too large",
		"\xc0\x80 overlong",
	} {
		jsonStringBoth(t, s)
	}
}

// Random strings biased towards the interesting bytes, plus a native fuzz
// target so the corpus can grow with `go test -fuzz`.
func TestWriteJSONString_RandomMatchesReference(t *testing.T) {
	t.Parallel()

	r := rand.New(rand.NewPCG(5, 6)) //nolint:gosec // deterministic seed so failures reproduce
	interesting := []byte{'"', '\\', '<', '>', '&', 0, 0x1f, 0x20, 0x7e, 0x7f, 0x80, 0xc2, 0xe2, 0xf0, 0xff, '\n', '\t'}
	for range 100000 {
		n := r.IntN(40)
		b := make([]byte, n)
		for i := range b {
			switch r.IntN(3) {
			case 0:
				b[i] = interesting[r.IntN(len(interesting))]
			case 1:
				b[i] = 'a' + byte(r.IntN(26)) //nolint:gosec // bounded by IntN
			default:
				b[i] = byte(r.IntN(256)) //nolint:gosec // bounded by IntN
			}
		}
		jsonStringBoth(t, string(b))
	}
}

func FuzzWriteJSONString(f *testing.F) {
	for _, s := range []string{"", "abc", `"\`, "\x00", "\xff", "\u2028", "a\xe2\x80b"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		jsonStringBoth(t, s)
		var got bytes.Buffer
		(&JSONWriter{}).writeJSONString(NewBytesBuffer(&got), s)
		if !utf8.Valid(got.Bytes()) {
			t.Fatalf("output is not valid UTF-8 for %q", s)
		}
	})
}

func BenchmarkWriteJSONString_Plain(b *testing.B) {
	benchWriteJSONString(b, "the quick brown fox jumps over the lazy dog, request completed in 42ms status=200")
}

func BenchmarkWriteJSONString_Mixed(b *testing.B) {
	benchWriteJSONString(b, "user said \"hello\"\tpath=C:\\tmp caf\u00e9 \u4e16\u754c line\nbreak and some more plain text after it")
}

func benchWriteJSONString(b *testing.B, s string) {
	var raw bytes.Buffer
	buf := NewBytesBuffer(&raw)
	w := &JSONWriter{}
	b.ReportAllocs()
	b.SetBytes(int64(len(s)))
	for b.Loop() {
		raw.Reset()
		w.writeJSONString(buf, s)
	}
}
