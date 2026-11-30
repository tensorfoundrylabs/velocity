//go:build !race

package velocity

import (
	"bytes"
	"io"
	"testing"
	"time"
)

// A hit and a miss both allocate nothing for layouts that fit the record.
// Excluded under -race because the detector changes allocation counts.
func TestSecondTimeCache_ZeroAllocs(t *testing.T) {
	loc := time.FixedZone("odd", 5*3600+30*60)
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "15:04:05", "2006-01-02 15:04:05.000"} {
		var c secondTimeCache
		buf := bytes.NewBuffer(make([]byte, 0, 256))
		base := time.Unix(1_700_000_000, 123)

		hit := testing.AllocsPerRun(500, func() {
			buf.Reset()
			c.write(buf, base, loc, layout)
		})
		if hit != 0 {
			t.Errorf("%q hit allocates %v times", layout, hit)
		}

		// A new second every call forces a miss and a publish each time.
		i := 0
		miss := testing.AllocsPerRun(500, func() {
			i++
			buf.Reset()
			c.write(buf, base.Add(time.Duration(i)*time.Second), loc, layout)
		})
		if miss != 0 {
			t.Errorf("%q miss allocates %v times", layout, miss)
		}
	}
}

// The record header, the path that uses the process-wide cache, stays
// allocation-free on a hit and on a miss; so does writeJSONTime, which formats
// Time field values straight through AppendFormat and never touches the cache.
func TestJSONTimestamp_ZeroAllocs(t *testing.T) {
	w := &JSONWriter{}
	buf := &jsonBuf{b: make([]byte, 0, 256)}
	now := time.Now()
	e := &Entry{Time: now, Level: LevelInfo}
	if allocs := testing.AllocsPerRun(500, func() {
		buf.b = buf.b[:0]
		w.writeJSONHeader(buf, e)
	}); allocs != 0 {
		t.Fatalf("writeJSONHeader (hit) allocates %v times", allocs)
	}
	if allocs := testing.AllocsPerRun(500, func() {
		buf.b = buf.b[:0]
		e.Time = e.Time.Add(time.Second)
		w.writeJSONHeader(buf, e)
	}); allocs != 0 {
		t.Fatalf("writeJSONHeader (miss) allocates %v times", allocs)
	}
	if allocs := testing.AllocsPerRun(500, func() {
		buf.b = buf.b[:0]
		w.writeJSONTime(buf, now)
	}); allocs != 0 {
		t.Fatalf("writeJSONTime allocates %v times", allocs)
	}
}

// The templated console timestamp allocates nothing, hit or miss.
func TestTemplateTimestamp_ZeroAllocs(t *testing.T) {
	for _, layout := range []string{time.RFC3339, time.RFC3339Nano, "2006-01-02 15:04:05.000"} {
		tmpl := NewTemplateBuilder().WithTimeFormat(layout).Build()
		var tc secondTimeCache
		buf := bytes.NewBuffer(make([]byte, 0, 256))
		e := &Entry{Time: time.Unix(1_700_000_000, 99)}
		for name, step := range map[string]time.Duration{"hit": 0, "miss": time.Second} {
			if allocs := testing.AllocsPerRun(500, func() {
				buf.Reset()
				e.Time = e.Time.Add(step)
				tmpl.writeTimestampWithTimezone(buf, e, nil, time.Local, &tc)
			}); allocs != 0 {
				t.Errorf("%q %s allocates %v times", layout, name, allocs)
			}
		}
	}
}

const tsVarLenLayout = "Monday, January 02 2006 at 15:04:05 MST -07:00 (Mon) ~~ ~~ ~~ ~~"

func tsTestConsole(layout string, tz *time.Location) *ConsoleWriter {
	w := NewConsoleWriterWithTimezone(io.Discard, nil, tz)
	tmpl := *w.template
	tmpl.timeFormat = layout
	w.template = &tmpl
	return w
}

// Console writers with different layouts must not evict each other's record:
// a shared cache is single-slot and allocated on every alternating line.
func TestConsoleTimestampCache_PerWriter(t *testing.T) {
	a := tsTestConsole(time.RFC3339, time.UTC)
	b := tsTestConsole("Monday, 02 January 2006 at 15:04:05 MST (UTC-07:00) week-day Mon Jan _2", time.UTC)
	if &a.templateTime == &b.templateTime {
		t.Fatal("console writers share a timestamp cache")
	}

	e := &Entry{Time: time.Unix(1_700_000_000, 5)}
	buf := bytes.NewBuffer(make([]byte, 0, 512))
	write := func() {
		buf.Reset()
		a.template.writeTimestampWithTimezone(buf, e, nil, time.UTC, &a.templateTime)
		buf.Reset()
		b.template.writeTimestampWithTimezone(buf, e, nil, time.UTC, &b.templateTime)
	}
	write() // warm both records
	seqA, seqB := a.templateTime.seq.Load(), b.templateTime.seq.Load()
	if allocs := testing.AllocsPerRun(500, write); allocs != 0 {
		t.Errorf("alternating writers allocate %v times per pair", allocs)
	}
	if a.templateTime.seq.Load() != seqA || b.templateTime.seq.Load() != seqB {
		t.Error("alternating writers republished their record, so they were not hitting")
	}
	if want := e.Time.UTC().Format(b.template.timeFormat); !bytes.Equal(buf.Bytes(), []byte(want)) {
		t.Errorf("got %q want %q", buf.Bytes(), want)
	}
}

// Status and group lines use the writer's own RFC3339 cache, not a global one.
func TestConsoleRFC3339Cache_PerWriter(t *testing.T) {
	a := tsTestConsole(time.RFC3339, time.UTC)
	b := tsTestConsole(time.RFC3339, time.UTC)
	if &a.rfc3339Time == &b.rfc3339Time {
		t.Fatal("writers share an RFC3339 cache")
	}
	// Different zones through one global cache would thrash; here each holds its own.
	zoneA, zoneB := time.UTC, time.FixedZone("odd", 5*3600+30*60)
	tm := time.Unix(1_700_000_000, 0)
	buf := bytes.NewBuffer(make([]byte, 0, 128))
	write := func() {
		buf.Reset()
		a.rfc3339Time.write(buf, tm, zoneA, time.RFC3339)
		buf.Reset()
		b.rfc3339Time.write(buf, tm, zoneB, time.RFC3339)
	}
	write()
	seqA, seqB := a.rfc3339Time.seq.Load(), b.rfc3339Time.seq.Load()
	write()
	if a.rfc3339Time.seq.Load() != seqA || b.rfc3339Time.seq.Load() != seqB {
		t.Error("writers did not both hit")
	}
}

// A layout whose output straddles the 64-byte record size allocates nothing
// per line, whichever side of the limit the line falls on, and renders what
// the standard library renders.
func TestSecondTimeCache_VariableLengthLayoutZeroAllocs(t *testing.T) {
	short := time.Date(2026, time.May, 1, 10, 0, 0, 0, time.UTC)
	long := time.Date(2026, time.September, 30, 10, 0, 0, 0, time.UTC)
	if len(short.Format(tsVarLenLayout)) > tsCacheBytes || len(long.Format(tsVarLenLayout)) <= tsCacheBytes {
		t.Fatal("layout no longer straddles the record size")
	}

	var c secondTimeCache
	buf := bytes.NewBuffer(make([]byte, 0, 256))
	c.write(buf, short, time.UTC, tsVarLenLayout) // caches the fitting output
	for name, tm := range map[string]time.Time{"short": short, "long": long} {
		if allocs := testing.AllocsPerRun(500, func() {
			buf.Reset()
			c.write(buf, tm, time.UTC, tsVarLenLayout)
		}); allocs != 0 {
			t.Errorf("%s lines allocate %v times", name, allocs)
		}
		if want := tm.Format(tsVarLenLayout); buf.String() != want {
			t.Errorf("%s: got %q want %q", name, buf.String(), want)
		}
	}
	if mode := c.meta.Load() >> 32 & 0xff; mode != tsModeNone {
		t.Errorf("mode %d, want uncacheable after an overflowing output", mode)
	}
}

// A shared template (TemplateDefault, or one Build() result given to several
// writers) must not make writers in different zones share one single-record
// cache and thrash it on every line. The writer owns the cache and passes it
// into each render, so it survives SetTemplate and SetTheme.
func TestConsoleTimestampCache_OwnedAcrossSetTemplateAndSetTheme(t *testing.T) {
	zoneA, zoneB := time.UTC, time.FixedZone("odd", 5*3600+30*60)
	built := NewTemplateBuilder().Build()
	tm := time.Unix(1_700_000_000, 0)
	for name, install := range map[string]func(w *ConsoleWriter){
		"nil":        func(w *ConsoleWriter) { w.SetTemplate(nil) },
		"shared":     func(w *ConsoleWriter) { w.SetTemplate(built) },
		"then theme": func(w *ConsoleWriter) { w.SetTemplate(built); w.SetTheme(noColourTheme) },
	} {
		var outA, outB bytes.Buffer
		a := NewConsoleWriterWithOptions(&outA, noColourTheme, zoneA, FieldDisplayInline)
		b := NewConsoleWriterWithOptions(&outB, noColourTheme, zoneB, FieldDisplayInline)
		install(a)
		install(b)
		ta, tb := a.snapshotState(), b.snapshotState()
		e := GetEntry()
		e.SetMessage("m")
		e.SetTime(tm)
		for _, w := range []*ConsoleWriter{a, b} {
			if err := w.Write(e); err != nil {
				t.Fatal(err)
			}
		}
		e.Release()
		// The writes themselves must have gone through each writer's own cache.
		if a.templateTime.sec.Load() != tm.Unix() || b.templateTime.sec.Load() != tm.Unix() {
			t.Errorf("%s: a write did not use its writer's timestamp cache", name)
		}
		if want := tm.In(zoneA).Format(ta.timeFormat); !bytes.Contains(outA.Bytes(), []byte(want)) {
			t.Errorf("%s: writer A %q lacks %q", name, outA.Bytes(), want)
		}
		if want := tm.In(zoneB).Format(tb.timeFormat); !bytes.Contains(outB.Bytes(), []byte(want)) {
			t.Errorf("%s: writer B %q lacks %q", name, outB.Bytes(), want)
		}

		// Both records are warm: alternating lines must hit, not republish.
		buf := bytes.NewBuffer(make([]byte, 0, 128))
		en := &Entry{Time: tm}
		pair := func() {
			buf.Reset()
			ta.writeTimestampWithTimezone(buf, en, nil, zoneA, &a.templateTime)
			buf.Reset()
			tb.writeTimestampWithTimezone(buf, en, nil, zoneB, &b.templateTime)
		}
		pair()
		seqA, seqB := a.templateTime.seq.Load(), b.templateTime.seq.Load()
		if allocs := testing.AllocsPerRun(200, pair); allocs != 0 {
			t.Errorf("%s: alternating writers allocate %v times per pair", name, allocs)
		}
		if a.templateTime.seq.Load() != seqA || b.templateTime.seq.Load() != seqB {
			t.Errorf("%s: alternating writers republished their record, so they were not hitting", name)
		}
	}
}
