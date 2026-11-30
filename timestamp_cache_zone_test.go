package velocity

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// A *time.Location can be overwritten in place (with_test.go does it to prove
// the logger snapshots nothing it should not). The cache is keyed on the
// pointer, so a hit must also see that the location's zone is no longer the
// one it published, or it serves the old zone's text until the second rolls.

var zoneMutationLayouts = []string{time.RFC3339, time.RFC3339Nano, "2006-01-02 15:04:05 MST"}

func TestSecondTimeCache_InPlaceLocationOverwriteIsNotStale(t *testing.T) {
	t.Parallel()
	tm := time.Unix(1_700_000_000, 123)
	for _, layout := range zoneMutationLayouts {
		t.Run(layout, func(t *testing.T) {
			t.Parallel()
			c := new(secondTimeCache)
			loc := *time.FixedZone("AAA", 0)
			// Warm: the second call is a hit for the unchanged zone.
			for range 2 {
				if got, want := string(c.appendTime(nil, tm, &loc, layout)), tm.In(&loc).Format(layout); got != want {
					t.Fatalf("before overwrite: got %q want %q", got, want)
				}
			}
			seq := c.seq.Load()
			c.appendTime(nil, tm, &loc, layout)
			if c.seq.Load() != seq {
				t.Fatal("an unchanged zone republished the record instead of hitting")
			}

			loc = *time.FixedZone("BBB", 3600)
			for i := range 3 {
				if got, want := string(c.appendTime(nil, tm, &loc, layout)), tm.In(&loc).Format(layout); got != want {
					t.Fatalf("after overwrite, call %d: got %q want %q", i, got, want)
				}
			}
			// Same offset, different abbreviation: the MST layout shows it, and
			// the cache must notice even though the numeric zone is unchanged.
			loc = *time.FixedZone("CCC", 3600)
			if got, want := string(c.appendTime(nil, tm, &loc, layout)), tm.In(&loc).Format(layout); got != want {
				t.Fatalf("after rename: got %q want %q", got, want)
			}
		})
	}
}

// Not parallel: it resets the process-wide JSON cache and then proves this
// test's record is resident in it. Left to run beside other tests, a newer
// second published by one of them keeps the warm-up from publishing and the
// overwrite is then formatted on a miss, which passes without the zone check.
func TestJSONWriter_InPlaceLocationOverwriteIsNotStale(t *testing.T) {
	jsonTime = secondTimeCache{}
	loc := *time.FixedZone("AAA", 0)
	var out bytes.Buffer
	w := NewJSONWriter(&out)
	tm := time.Unix(1_700_000_000, 123)
	e := GetEntry()
	defer e.Release()
	e.SetMessage("m")
	e.SetTime(tm.In(&loc))
	for range 2 {
		out.Reset()
		if err := w.Write(e); err != nil {
			t.Fatal(err)
		}
	}
	if jsonTime.sec.Load() != tm.Unix() || jsonTime.loc.Load() != &loc {
		t.Fatal("the warm-up did not leave this test's second and location in the cache, so the overwrite would only exercise a miss")
	}
	loc = *time.FixedZone("BBB", 3600)
	out.Reset()
	if err := w.Write(e); err != nil {
		t.Fatal(err)
	}
	if want := tm.In(&loc).Format(time.RFC3339Nano); !strings.Contains(out.String(), want) {
		t.Errorf("json %q lacks %q", out.String(), want)
	}
}

func TestConsoleWriter_InPlaceLocationOverwriteIsNotStale(t *testing.T) {
	t.Parallel()
	tm := time.Unix(1_700_000_000, 0)
	for _, mode := range []string{"template", "template-mst", "status-tty", "group-tty"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			layout := time.RFC3339
			loc := *time.FixedZone("AAA", 0)
			var out bytes.Buffer
			w := NewConsoleWriterWithOptions(&out, noColourTheme, &loc, FieldDisplayInline)
			if mode == "template-mst" {
				layout = "2006-01-02 15:04:05 MST"
				w.SetTemplate(NewTemplateBuilder().WithTimeFormat(layout).Build())
			}
			e := GetEntry()
			defer e.Release()
			e.SetMessage("m")
			e.SetTime(tm)
			write := func() error {
				switch mode {
				case "status-tty":
					w.isTTY = true
					e.statusKind = StatusOK
					return w.WriteStatus(e)
				case "group-tty":
					w.isTTY = true
					return w.WriteGroupSecure(e, []GroupItem{{Text: "item"}}, false, redactedMark)
				}
				return w.Write(e)
			}
			for range 2 {
				out.Reset()
				if err := write(); err != nil {
					t.Fatal(err)
				}
			}
			if want := tm.In(&loc).Format(layout); !strings.Contains(out.String(), want) {
				t.Fatalf("before overwrite: %q lacks %q", out.String(), want)
			}
			loc = *time.FixedZone("BBB", 3600)
			out.Reset()
			if err := write(); err != nil {
				t.Fatal(err)
			}
			if want := tm.In(&loc).Format(layout); !strings.Contains(out.String(), want) {
				t.Errorf("after overwrite: %q lacks %q", out.String(), want)
			}
		})
	}
}

// A zone abbreviation too long for the record used to publish the layout as
// uncacheable, and a process-wide cache then formatted every later record the
// slow way, including ordinary UTC ones. RFC3339 and RFC3339Nano print only the
// offset, so the name is irrelevant to them and must not cost the cache.
func TestSecondTimeCache_LongZoneNameDoesNotDisableCache(t *testing.T) {
	long := time.FixedZone(strings.Repeat("x", 1<<16), 3600)
	base := time.Unix(1_700_000_000, 5)
	for layout, wantMode := range map[string]uint64{time.RFC3339: tsModeWhole, time.RFC3339Nano: tsModeNano} {
		var c secondTimeCache
		for i, loc := range []*time.Location{time.UTC, long, time.UTC, time.UTC, long, long} {
			tm := base.Add(time.Duration(i) * time.Second)
			if got, want := string(c.appendTime(nil, tm, loc, layout)), tm.In(loc).Format(layout); got != want {
				t.Fatalf("%s record %d: got %q want %q", layout, i, got, want)
			}
		}
		if mode := c.meta.Load() >> 32 & 0xff; mode != wantMode {
			t.Errorf("%s: mode %d after a long zone name, want %d", layout, mode, wantMode)
		}
		if got, want := c.sec.Load(), base.Add(5*time.Second).Unix(); got != want {
			t.Errorf("%s: cached second %d, want %d (the cache stopped publishing)", layout, got, want)
		}
	}
}

// The same through the JSON header, which uses the process-wide cache. Not
// parallel: it resets and inspects that cache.
func TestJSONWriter_LongZoneNameDoesNotDisableCache(t *testing.T) {
	jsonTime = secondTimeCache{}
	w := NewJSONWriter(&bytes.Buffer{})
	e := GetEntry()
	defer e.Release()
	e.SetMessage("m")

	long := time.FixedZone(strings.Repeat("x", 1<<16), 0)
	base := time.Unix(1_700_000_000, 5)
	for i, loc := range []*time.Location{time.UTC, long, time.UTC, time.UTC} {
		e.SetTime(base.Add(time.Duration(i) * time.Second).In(loc))
		if err := w.Write(e); err != nil {
			t.Fatal(err)
		}
	}
	if mode := jsonTime.meta.Load() >> 32 & 0xff; mode != tsModeNano {
		t.Errorf("json header cache mode %d after a long zone name, want %d", mode, tsModeNano)
	}
	if got, want := jsonTime.sec.Load(), base.Add(3*time.Second).Unix(); got != want {
		t.Errorf("cached second %d, want %d", got, want)
	}
}

// A layout that prints the abbreviation still formats a record whose name does
// not fit, exactly, and the cache keeps serving the layout afterwards.
func TestSecondTimeCache_LongZoneNameWithMSTLayout(t *testing.T) {
	t.Parallel()
	const layout = "2006-01-02 15:04:05 MST"
	long := time.FixedZone(strings.Repeat("x", 1<<16), 0)
	var c secondTimeCache
	base := time.Unix(1_700_000_000, 0)
	for i, loc := range []*time.Location{time.UTC, long, time.UTC, time.UTC} {
		tm := base.Add(time.Duration(i) * time.Second)
		if got, want := string(c.appendTime(nil, tm, loc, layout)), tm.In(loc).Format(layout); got != want {
			t.Fatalf("record %d: got %q want %q", i, got, want)
		}
	}
}

// The template path hands the same cache the long-named zone, so it keeps
// caching for later records too.
func TestTemplateTimestamp_LongZoneNameDoesNotDisableCache(t *testing.T) {
	t.Parallel()
	tmpl := NewTemplateBuilder().WithTimeFormat(time.RFC3339Nano).Build()
	long := time.FixedZone(strings.Repeat("x", 1<<16), 0)
	var c secondTimeCache
	base := time.Unix(1_700_000_000, 5)
	for i, loc := range []*time.Location{time.UTC, long, time.UTC, time.UTC} {
		var buf bytes.Buffer
		e := &Entry{Time: base.Add(time.Duration(i) * time.Second)}
		tmpl.writeTimestampWithTimezone(&buf, e, nil, loc, &c)
		if want := e.Time.In(loc).Format(time.RFC3339Nano); buf.String() != want {
			t.Fatalf("record %d: got %q want %q", i, buf.String(), want)
		}
	}
	if mode := c.meta.Load() >> 32 & 0xff; mode != tsModeNano {
		t.Errorf("template cache mode %d after a long zone name, want %d", mode, tsModeNano)
	}
	if got, want := c.sec.Load(), base.Add(3*time.Second).Unix(); got != want {
		t.Errorf("cached second %d, want %d", got, want)
	}
}

// "PM" is a layout element, so in "PMST" the zone abbreviation is not printed
// and the oversized name must not be kept (its length would spill out of its
// 16 bits in the record's meta word and read as the unused flag). A second
// call in the same second must be a plain hit that leaves the record alone.
func TestSecondTimeCache_LongZoneNameInPMSTLayoutIsNotKept(t *testing.T) {
	t.Parallel()
	const layout = "PMST -07:00"
	long := time.FixedZone(strings.Repeat("x", 1<<17), 3600)
	var c secondTimeCache
	tm := time.Unix(1_700_000_000, 0)
	for i := range 2 {
		if got, want := string(c.appendTime(nil, tm, long, layout)), tm.In(long).Format(layout); got != want {
			t.Fatalf("call %d: got %q want %q", i, got, want)
		}
		if i == 0 {
			seq := c.seq.Load()
			defer func() {
				if got := c.seq.Load(); got != seq {
					t.Errorf("seq %d after the second call, want %d (the record was republished)", got, seq)
				}
			}()
		}
	}
}

// A zone name that cannot fit the record's 16-bit length is never published,
// whatever the layout rule said about it.
func TestSecondTimeCache_PublishRefusesOversizedKeptName(t *testing.T) {
	t.Parallel()
	var c secondTimeCache
	const layout = "MST"
	c.publish(0, 1_700_000_000, time.UTC, layout, tsModeWhole, []byte("xx"), 2, 0, strings.Repeat("x", 1<<16), 0)
	if mode := c.meta.Load() >> 32 & 0xff; mode != tsModeNone {
		t.Errorf("mode %d after publishing an oversized kept name, want %d", mode, tsModeNone)
	}
}

// layoutShowsZoneName must agree with the standard library about whether the
// abbreviation is printed: format the same instant under two zones that differ
// only in name and see whether the text differs.
func TestLayoutShowsZoneName_MatchesStdlib(t *testing.T) {
	t.Parallel()
	a, b := time.FixedZone("AAA", 3600), time.FixedZone("BBB", 3600)
	tm := time.Unix(1_700_000_000, 0)
	for _, layout := range []string{
		"PMST", "PPMST", "PMSTP", "PMST MST", "MST", "Mon MST", "Monday", "Jan",
		"3PM", "15:04 MST", "PMST -07:00", "MMST", "PM MST", "2006-01-02T15:04:05Z07:00",
		time.RFC1123, time.RFC822, time.Kitchen, "3:04PMST",
	} {
		want := tm.In(a).Format(layout) != tm.In(b).Format(layout)
		if got := layoutShowsZoneName(layout); got != want {
			t.Errorf("layoutShowsZoneName(%q) = %v, stdlib prints the name: %v", layout, got, want)
		}
	}
}
