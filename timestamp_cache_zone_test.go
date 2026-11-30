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

func TestJSONWriter_InPlaceLocationOverwriteIsNotStale(t *testing.T) {
	t.Parallel()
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
