//go:build !race

package velocity

import (
	"bytes"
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

// The JSON header path stays allocation-free with the cache in place.
func TestJSONTimestamp_ZeroAllocs(t *testing.T) {
	w := &JSONWriter{}
	buf := NewBytesBuffer(bytes.NewBuffer(make([]byte, 0, 256)))
	now := time.Now()
	if allocs := testing.AllocsPerRun(500, func() {
		buf.buf.Reset()
		w.writeJSONTime(buf, now)
	}); allocs != 0 {
		t.Fatalf("writeJSONTime allocates %v times", allocs)
	}
}

// The templated console timestamp allocates nothing, hit or miss.
func TestTemplateTimestamp_ZeroAllocs(t *testing.T) {
	for _, layout := range []string{time.RFC3339, time.RFC3339Nano, "2006-01-02 15:04:05.000"} {
		tmpl := NewTemplateBuilder().WithTimeFormat(layout).Build()
		buf := bytes.NewBuffer(make([]byte, 0, 256))
		e := &Entry{Time: time.Unix(1_700_000_000, 99)}
		for name, step := range map[string]time.Duration{"hit": 0, "miss": time.Second} {
			if allocs := testing.AllocsPerRun(500, func() {
				buf.Reset()
				e.Time = e.Time.Add(step)
				tmpl.writeTimestampWithTimezone(buf, e, nil, time.Local)
			}); allocs != 0 {
				t.Errorf("%q %s allocates %v times", layout, name, allocs)
			}
		}
	}
}
