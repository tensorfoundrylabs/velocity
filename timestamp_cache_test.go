package velocity

import (
	"bytes"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"
	"time"
)

// tsTestLocations returns the zones the cache is checked against. Named zones
// that the host lacks tzdata for are skipped rather than failing, so the test
// does not depend on the CI image.
func tsTestLocations(t testing.TB) []*time.Location {
	t.Helper()
	locs := []*time.Location{
		time.UTC,
		time.Local,
		time.FixedZone("odd", 5*3600+30*60+17),
		time.FixedZone("neg", -9*3600-30*60-41),
		time.FixedZone("tiny", -30),
		// Offsets of 100h or more widen the RFC3339 hour field past two digits.
		time.FixedZone("wide", 100*3600),
		time.FixedZone("widenegsec", -(100*3600 + 30)),
		time.FixedZone("wider", 10000*3600),
	}
	for _, name := range []string{"America/St_Johns", "Asia/Kathmandu", "Australia/Lord_Howe", "Australia/Sydney", "America/Los_Angeles"} {
		loc, err := time.LoadLocation(name)
		if err != nil {
			t.Logf("skipping %s: %v", name, err)
			continue
		}
		locs = append(locs, loc)
	}
	return locs
}

var tsTestLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	time.RFC1123,
	time.RFC1123Z,
	time.Kitchen,
	"15:04:05",
	"2006-01-02 15:04:05",
	"2006-01-02 15:04:05.000",    // fractional: must never be cached as a whole string
	"2006-01-02 15:04:05,999999", // comma form of the same
	"15:04:05.000 MST",           // fractional in the middle
	"Monday, 02-Jan-06 15:04:05 MST",
	"2006-01-02T15:04:05.999999999Z07:00 extra text that pushes the output well past the record size of sixty-four bytes",
	"",
	"literal only",
}

// tsRandomInstant spans negative years and years beyond 9999, where the
// standard library changes how it writes the year.
func tsRandomInstant(r *rand.Rand, i int) time.Time {
	nanos := []int64{0, 1, 10, 100, 120000000, 999999999, 500000000, 123456789, 100000}
	ns := nanos[i%len(nanos)]
	if i%3 == 0 {
		ns = r.Int64N(1_000_000_000)
	}
	var sec int64
	switch i % 4 {
	case 0:
		sec = r.Int64N(4_000_000_000) // 1970 to about 2096
	case 1:
		sec = 1_700_000_000 + r.Int64N(100_000_000)
	case 2:
		sec = r.Int64N(400_000_000_000) - 70_000_000_000 // far outside 0000-9999
	default:
		sec = r.Int64N(2_000_000_000_000) - 1_000_000_000_000
	}
	return time.Unix(sec, ns)
}

// The cache must produce exactly what AppendFormat produces, for every layout
// and zone, on misses and on hits. A fresh and a shared cache both run: the
// shared one sees layouts and zones alternate, which exercises replacement.
func TestSecondTimeCache_MatchesStdlib(t *testing.T) {
	t.Parallel()

	locs := tsTestLocations(t)
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // deterministic seed so failures reproduce
	var shared secondTimeCache
	for i := range 60000 {
		layout := tsTestLayouts[i%len(tsTestLayouts)]
		loc := locs[(i/len(tsTestLayouts))%len(locs)]
		tm := tsRandomInstant(r, i).In(loc)

		fresh := &secondTimeCache{}
		for pass, c := range []*secondTimeCache{fresh, fresh, &shared, &shared} {
			// Same second again with other nanoseconds, to hit the record.
			probe := tm
			if pass%2 == 1 {
				probe = time.Unix(tm.Unix(), r.Int64N(1_000_000_000)).In(loc)
			}
			want := probe.In(loc).AppendFormat(nil, layout)
			got := c.appendTime([]byte("pre:"), probe, loc, layout)
			if string(got) != "pre:"+string(want) {
				t.Fatalf("layout %q loc %v instant %d.%09d pass %d:\n got  %q\n want %q", layout, loc, probe.Unix(), probe.Nanosecond(), pass, got, "pre:"+string(want))
			}
		}
	}
}

// Walk every second boundary around each zone transition, where an offset or
// abbreviation changes mid-cache. Lord Howe shifts by 30 minutes, St John's and
// Kathmandu have non-hour offsets.
func TestSecondTimeCache_ZoneTransitions(t *testing.T) {
	t.Parallel()

	for _, loc := range tsTestLocations(t) {
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, time.RFC1123} {
			var c secondTimeCache
			probe := time.Date(2022, 1, 1, 0, 0, 0, 0, loc)
			for range 12 {
				_, end := probe.ZoneBounds()
				if end.IsZero() {
					break
				}
				for off := -3 * time.Second; off <= 3*time.Second; off += 250 * time.Millisecond {
					tm := end.Add(off).In(loc)
					want := tm.AppendFormat(nil, layout)
					if got := c.appendTime(nil, tm, loc, layout); string(got) != string(want) {
						t.Fatalf("%v %q at %v: got %q want %q", loc, layout, tm, got, want)
					}
				}
				probe = end.Add(time.Second)
			}
		}
	}
}

// Same instant in two zones is a different record: the offset must follow the
// location, not the second.
func TestSecondTimeCache_LocationIsPartOfTheKey(t *testing.T) {
	t.Parallel()

	var c secondTimeCache
	tm := time.Unix(1_700_000_000, 5)
	a, b := time.FixedZone("a", 3600), time.FixedZone("b", -7200)
	for range 3 {
		for _, loc := range []*time.Location{a, b, time.UTC} {
			want := tm.In(loc).AppendFormat(nil, time.RFC3339Nano)
			if got := c.appendTime(nil, tm, loc, time.RFC3339Nano); string(got) != string(want) {
				t.Fatalf("%v: got %q want %q", loc, got, want)
			}
		}
	}
}

// An older second must not displace a newer record for good, and a far-future
// timestamp must not pin the cache: after enough stale misses it recovers.
func TestSecondTimeCache_RecoversFromFutureRecord(t *testing.T) {
	t.Parallel()

	var c secondTimeCache
	future := time.Unix(4_000_000_000, 0).UTC()
	now := time.Unix(1_700_000_000, 0).UTC()
	c.appendTime(nil, future, time.UTC, time.RFC3339)
	for range 3 * tsRecoverEvery {
		c.appendTime(nil, now, time.UTC, time.RFC3339)
	}
	if got := c.sec.Load(); got != now.Unix() {
		t.Fatalf("cache still pinned to second %d, want %d", got, now.Unix())
	}
}

// Many goroutines read and replace the record at once. Every result must match
// the standard library, and -race must stay quiet.
func TestSecondTimeCache_Concurrent(t *testing.T) {
	t.Parallel()

	locs := tsTestLocations(t)
	layouts := []string{time.RFC3339Nano, time.RFC3339, time.RFC1123, "2006-01-02 15:04:05.000"}
	var c secondTimeCache
	var wg sync.WaitGroup
	errs := make(chan string, 16)
	for g := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := rand.New(rand.NewPCG(uint64(g), 99)) //nolint:gosec // deterministic seed so failures reproduce
			base := time.Unix(1_700_000_000, 0)
			for i := range 20000 {
				// A few distinct seconds, moving forward, shared between workers.
				tm := base.Add(time.Duration(i/500)*time.Second + time.Duration(r.Int64N(1_000_000_000)))
				loc := locs[(i/2000+g)%len(locs)]
				layout := layouts[(i/700)%len(layouts)]
				want := tm.In(loc).AppendFormat(nil, layout)
				if got := c.appendTime(nil, tm, loc, layout); string(got) != string(want) {
					select {
					case errs <- layout + ": got " + string(got) + " want " + string(want):
					default:
					}
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
}

// The JSON writer's timestamp is the standard RFC3339Nano text.
func TestJSONTimestamp_MatchesStdlibAcrossZones(t *testing.T) {
	t.Parallel()

	locs := tsTestLocations(t)
	w := &JSONWriter{}
	r := rand.New(rand.NewPCG(3, 4)) //nolint:gosec // deterministic seed so failures reproduce
	for i := range 20000 {
		tm := tsRandomInstant(r, i).In(locs[i%len(locs)])
		buf := &jsonBuf{}
		w.writeJSONTime(buf, tm)
		if want := `"` + tm.Format(time.RFC3339Nano) + `"`; string(buf.b) != want {
			t.Fatalf("got %s want %s", buf.b, want)
		}
	}
}

func BenchmarkJSONTimestamp_Stdlib(b *testing.B) {
	buf := bytes.NewBuffer(make([]byte, 0, 256))
	bb := NewBytesBuffer(buf)
	now := time.Now()
	b.ReportAllocs()
	for b.Loop() {
		buf.Reset()
		bb.AppendTime(now, time.RFC3339Nano)
	}
}

func BenchmarkJSONTimestamp_Cached(b *testing.B) {
	buf := bytes.NewBuffer(make([]byte, 0, 256))
	var c secondTimeCache
	now := time.Now()
	b.ReportAllocs()
	for b.Loop() {
		buf.Reset()
		c.write(buf, now, now.Location(), time.RFC3339Nano)
	}
}

// Zone offsets of 100h or more print a wider hour field, so the cached
// prefix/suffix split must come from the text, not a fixed zone length.
func TestSecondTimeCache_WideZonesMatchStdlib(t *testing.T) {
	t.Parallel()

	for _, off := range []int{100 * 3600, -100 * 3600, 100*3600 + 30, 10000 * 3600, 99*3600 + 59*60} {
		loc := time.FixedZone("x", off)
		tm := time.Date(2026, 11, 30, 12, 0, 0, 123456789, time.UTC)
		want := tm.In(loc).Format(time.RFC3339Nano)

		var c secondTimeCache
		for range 3 { // miss, then hits
			if got := string(c.appendTime(nil, tm, loc, time.RFC3339Nano)); got != want {
				t.Fatalf("offset %d cache: got %s want %s", off, got, want)
			}
		}

		w := &JSONWriter{}
		for range 3 {
			buf := &jsonBuf{}
			w.writeJSONTime(buf, tm.In(loc))
			if got := string(buf.b); got != `"`+want+`"` {
				t.Fatalf("offset %d json: got %s want %q", off, got, want)
			}
		}

		tpl := Template{timeFormat: time.RFC3339Nano}
		tpl.initCache()
		e := &Entry{Time: tm}
		for range 3 {
			var out bytes.Buffer
			tpl.writeTimestampWithTimezone(&out, e, nil, loc, nil)
			if out.String() != want {
				t.Fatalf("offset %d template: got %s want %s", off, out.String(), want)
			}
		}
	}
}

// A Time field in another second must not evict the header's cached record.
// Not parallel: it reads the process-wide header cache's record, which any
// concurrently running JSON test would move.
func TestJSONTimestamp_TimeFieldLeavesHeaderCacheAlone(t *testing.T) {
	var out bytes.Buffer
	w := NewJSONWriter(&out)
	// Both instants are far in the future so a stray writer logging time.Now
	// elsewhere in the process cannot displace the header record, and the field
	// is the later of the two, which is what would evict it.
	hdr := time.Date(2800, time.March, 3, 4, 5, 6, 7, time.UTC)
	field := time.Date(8999, time.December, 31, 23, 59, 59, 123_456_789, time.FixedZone("odd", 5*3600+30*60))
	e := &Entry{Time: hdr, Level: LevelInfo, Message: "m", Fields: []Field{Time("when", field)}}

	// A stale record from an earlier test is displaced at the latest by the
	// periodic recovery miss, so the header settles within tsRecoverEvery+1 writes.
	for i := 0; jsonTime.sec.Load() != hdr.Unix() && i <= tsRecoverEvery; i++ {
		if err := w.Write(e); err != nil {
			t.Fatal(err)
		}
	}
	// While the field shares the header's cache, the later field second takes
	// the record and the header can no longer win it back.
	held := 0
	for range 100 {
		out.Reset()
		if err := w.Write(e); err != nil {
			t.Fatal(err)
		}
		if jsonTime.sec.Load() == hdr.Unix() {
			held++
		}
	}
	if held != 100 {
		t.Errorf("header record held after %d of 100 records: the Time field is evicting it", held)
	}
	want := `"timestamp":"` + hdr.Format(time.RFC3339Nano) + `"`
	if !strings.Contains(out.String(), want) || !strings.Contains(out.String(), `"when":"`+field.Format(time.RFC3339Nano)+`"`) {
		t.Errorf("output differs from stdlib: %s", out.String())
	}
}

// BenchmarkSecondTimeCache_Hit prices a steady hit (including the check that
// the location's zone is unchanged) against plain AppendFormat on the same
// layout and zone. Stdlib is the control: it does not touch the cache.
func BenchmarkSecondTimeCache_Hit(b *testing.B) {
	tm := time.Unix(1_700_000_000, 123456789)
	for _, zone := range []struct {
		loc  *time.Location
		name string
	}{
		{time.Local, "Local"},
		{time.UTC, "UTC"},
		{time.FixedZone("AEDT", 11*3600), "Fixed"},
	} {
		for _, layout := range []string{time.RFC3339, time.RFC3339Nano} {
			b.Run(zone.name+"/"+layout+"/Cached", func(b *testing.B) {
				var c secondTimeCache
				buf := make([]byte, 0, 128)
				b.ReportAllocs()
				for b.Loop() {
					buf = c.appendTime(buf[:0], tm, zone.loc, layout)
				}
			})
			b.Run(zone.name+"/"+layout+"/Stdlib", func(b *testing.B) {
				buf := make([]byte, 0, 128)
				b.ReportAllocs()
				for b.Loop() {
					buf = tm.In(zone.loc).AppendFormat(buf[:0], layout)
				}
			})
		}
	}
}
