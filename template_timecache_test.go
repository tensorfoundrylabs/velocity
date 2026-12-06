package velocity

import (
	"bytes"
	"math/rand/v2"
	"strings"
	"testing"
	"time"
)

// consoleLayouts covers every built-in template layout plus the shapes a user
// can supply: whole-second, fractional (never cached whole), RFC3339Nano, and
// one too long for the cache record.
var consoleLayouts = []string{
	TemplateDefault.timeFormat,
	TemplateJSON.timeFormat,
	time.RFC3339Nano,
	time.Kitchen,
	time.RFC1123,
	"15:04:05",
	"2006-01-02 15:04:05.000",
	"15:04:05.999 MST",
	"2006-01-02T15:04:05,000000Z07:00",
	"Mon Jan _2 15:04:05 2006 -0700 MST and a long literal tail to overflow the sixty-four byte record",
}

// Every layout renders exactly what a direct format renders, through the
// template's own cache, on first sight of a second and on repeats.
func TestTemplateTimestamp_MatchesStdlib(t *testing.T) {
	t.Parallel()

	locs := tsTestLocations(t)
	r := rand.New(rand.NewPCG(7, 8)) //nolint:gosec // deterministic seed so failures reproduce
	for _, layout := range consoleLayouts {
		tmpl := NewTemplateBuilder().WithTimeFormat(layout).Build()
		var tc secondTimeCache
		for i := range 4000 {
			loc := locs[i%len(locs)]
			e := &Entry{Time: tsRandomInstant(r, i)}
			for range 2 {
				var buf bytes.Buffer
				tmpl.writeTimestampWithTimezone(&buf, e, nil, loc, &tc)
				if want := e.Time.In(loc).Format(layout); buf.String() != want {
					t.Fatalf("layout %q loc %v instant %d.%09d: got %q want %q", layout, loc, e.Time.Unix(), e.Time.Nanosecond(), buf.String(), want)
				}
				// Same second, new nanoseconds: the cached whole string must not
				// leak into a layout that shows them.
				e.Time = time.Unix(e.Time.Unix(), r.Int64N(1_000_000_000))
			}
		}
	}
}

// The built-in templates and a bare literal that never ran initCache both work.
func TestTemplateTimestamp_BuiltInsAndUninitialised(t *testing.T) {
	t.Parallel()

	tm := time.Unix(1_700_000_000, 123_456_789)
	loc := time.FixedZone("odd", 5*3600+30*60+17)
	for name, tmpl := range map[string]*Template{
		"default":       TemplateDefault,
		"json":          TemplateJSON,
		"uninitialised": {timeFormat: time.RFC3339Nano},
	} {
		var buf bytes.Buffer
		tmpl.writeTimestampWithTimezone(&buf, &Entry{Time: tm}, nil, loc, nil)
		if want := tm.In(loc).Format(tmpl.timeFormat); buf.String() != want {
			t.Errorf("%s: got %q want %q", name, buf.String(), want)
		}
	}
}

// Changing timeFormat on a live template (the TimeFormat config path does) is
// picked up immediately: the cache is keyed by layout, so no stale text.
func TestTemplateTimestamp_LayoutChangeIsNotStale(t *testing.T) {
	t.Parallel()

	tmpl := NewTemplateBuilder().Build()
	var tc secondTimeCache
	tm := time.Unix(1_700_000_000, 42)
	for _, layout := range []string{time.RFC3339, time.Kitchen, time.RFC3339, "2006-01-02 15:04:05.000", time.RFC3339Nano} {
		tmpl.timeFormat = strings.Clone(layout) // same bytes, different identity
		var buf bytes.Buffer
		tmpl.writeTimestampWithTimezone(&buf, &Entry{Time: tm}, nil, time.UTC, &tc)
		if want := tm.UTC().Format(layout); buf.String() != want {
			t.Fatalf("layout %q: got %q want %q", layout, buf.String(), want)
		}
	}
}

// The console writer's own fixed-RFC3339 lines (the template, the default
// template SetTemplate(nil) installs, the template-less plain line, status, group)
// carry the standard timestamp for the display zone.
func TestConsoleWriter_FixedRFC3339LinesMatchStdlib(t *testing.T) {
	t.Parallel()

	const noTemplate = "no-template"
	loc := time.FixedZone("odd", -(3*3600 + 30*60))
	r := rand.New(rand.NewPCG(9, 10)) //nolint:gosec // deterministic seed so failures reproduce
	for _, mode := range []string{"template", "default-template", noTemplate, "status-tty", "group-tty"} {
		for i := range 300 {
			var out bytes.Buffer
			w := NewConsoleWriterWithOptions(&out, noColourTheme, loc, FieldDisplayInline)
			tm := tsRandomInstant(r, i)
			e := GetEntry()
			e.SetMessage("msg")
			e.SetTime(tm)
			var err error
			switch mode {
			case "template":
			case "default-template":
				w.SetTemplate(nil)
			case noTemplate:
				// formatEntrySecure runs only for a writer with no template, which no
				// constructor or SetTemplate produces (nil installs the default), so
				// it is reached here by clearing the field on an unpublished writer.
				w.template = nil
			case "status-tty":
				w.isTTY = true
				e.statusKind = StatusOK
				err = w.WriteStatus(e)
			case "group-tty":
				w.isTTY = true
				err = w.WriteGroupSecure(e, []GroupItem{{Text: "item"}}, false, redactedMark)
			}
			if mode == "template" || mode == "default-template" || mode == noTemplate {
				err = w.Write(e)
			}
			if err != nil {
				t.Fatalf("%s: %v", mode, err)
			}
			if want := tm.In(loc).Format(time.RFC3339); !strings.Contains(out.String(), want) {
				t.Fatalf("%s instant %d: %q lacks %q", mode, tm.Unix(), out.String(), want)
			}
			// The plain line is "[stamp] [LEVEL] ..."; only formatEntrySecure writes it.
			if want := "[" + tm.In(loc).Format(time.RFC3339) + "] ["; mode == noTemplate && !strings.HasPrefix(out.String(), want) {
				t.Fatalf("no-template instant %d: %q does not start with %q", tm.Unix(), out.String(), want)
			}
			e.Release()
		}
	}
}

func BenchmarkConsoleTimestamp_Stdlib(b *testing.B) {
	buf := bytes.NewBuffer(make([]byte, 0, 256))
	now := time.Now()
	b.ReportAllocs()
	for b.Loop() {
		buf.Reset()
		buf.Write(now.In(time.Local).AppendFormat(buf.AvailableBuffer(), time.RFC3339))
	}
}

func BenchmarkConsoleTimestamp_Cached(b *testing.B) {
	var tc secondTimeCache
	buf := bytes.NewBuffer(make([]byte, 0, 256))
	tmpl := NewTemplateBuilder().Build()
	e := &Entry{Time: time.Now()}
	b.ReportAllocs()
	for b.Loop() {
		buf.Reset()
		tmpl.writeTimestampWithTimezone(buf, e, nil, time.Local, &tc)
	}
}

// The template's write path really goes through its cache, and picks the mode
// from the layout: whole string for RFC3339, split for RFC3339Nano, and the
// standard library for a fractional layout the whole-string form would break.
func TestTemplateTimestamp_UsesCacheByLayoutMode(t *testing.T) {
	t.Parallel()

	tm := time.Unix(1_700_000_000, 5)
	for layout, wantMode := range map[string]uint64{
		time.RFC3339:     tsModeWhole,
		time.RFC3339Nano: tsModeNano,
		"15:04:05.000":   tsModeNone,
	} {
		tmpl := NewTemplateBuilder().WithTimeFormat(layout).Build()
		var tc secondTimeCache
		var buf bytes.Buffer
		tmpl.writeTimestampWithTimezone(&buf, &Entry{Time: tm}, nil, time.UTC, &tc)
		if got := tc.meta.Load() >> 32 & 0xff; got != wantMode {
			t.Errorf("layout %q cached in mode %d, want %d", layout, got, wantMode)
		}
		if wantMode != tsModeNone && tc.sec.Load() != tm.Unix() {
			t.Errorf("layout %q: second not cached", layout)
		}
	}
}

// SetTemplate installs the caller's template itself, as v2.3.0 did: changing
// the builder's template after Build() is seen by the writer's next line, until
// a SetTheme (which has always copied) detaches it.
func TestConsoleSetTemplate_InstallsCallersTemplate(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	w := NewConsoleWriter(&out, noColourTheme)
	b := NewTemplateBuilder().WithTime(false).WithFields(true)
	w.SetTemplate(b.Build())

	write := func() string {
		out.Reset()
		e := GetEntry()
		defer e.Release()
		e.SetLevel(LevelInfo)
		e.SetMessage("hello")
		e.SetTime(time.Unix(1_700_000_000, 0))
		e.Fields = append(e.Fields, String("probekey", "probeval"))
		if err := w.Write(e); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}

	if got := write(); !strings.Contains(got, "probekey") {
		t.Fatalf("fields missing before the builder change: %q", got)
	}
	b.WithFields(false)
	if got := write(); strings.Contains(got, "probekey") {
		t.Errorf("builder change after SetTemplate not seen by the writer: %q", got)
	}
}

// Two writers in different zones sharing one Build() result keep separate
// timestamp records: each write lands in its own writer's cache and renders
// its own zone.
func TestConsoleSetTemplate_SharedBuildKeepsPerWriterCache(t *testing.T) {
	t.Parallel()

	built := NewTemplateBuilder().WithTimeFormat(time.RFC3339).Build()
	zoneA, zoneB := time.UTC, time.FixedZone("odd", 5*3600+30*60)
	var outA, outB bytes.Buffer
	a := NewConsoleWriterWithTimezone(&outA, noColourTheme, zoneA)
	b := NewConsoleWriterWithTimezone(&outB, noColourTheme, zoneB)
	a.SetTemplate(built)
	b.SetTemplate(built)
	if a.template != built || b.template != built {
		t.Fatal("SetTemplate did not install the shared template")
	}

	tm := time.Unix(1_700_000_000, 0)
	for _, w := range []*ConsoleWriter{a, b} {
		e := GetEntry()
		e.SetMessage("m")
		e.SetTime(tm)
		if err := w.Write(e); err != nil {
			t.Fatal(err)
		}
		e.Release()
	}
	if a.templateTime.sec.Load() != tm.Unix() || b.templateTime.sec.Load() != tm.Unix() {
		t.Error("a write did not publish into its own writer's timestamp cache")
	}
	for _, tc := range []struct {
		out  *bytes.Buffer
		zone *time.Location
	}{{&outA, zoneA}, {&outB, zoneB}} {
		if want := tm.In(tc.zone).Format(time.RFC3339); !strings.Contains(tc.out.String(), want) {
			t.Errorf("output %q lacks %q", tc.out.String(), want)
		}
	}
}
