package velocity

import (
	"bytes"
	"encoding/binary"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"
)

// secondTimeCache holds the text of one formatted wall second so the common
// case of many log lines in the same second formats nothing: a hit copies the
// cached bytes (and, for RFC3339Nano, appends only the nanoseconds).
//
// It is a sequence lock over a few atomic words. seq is odd while a writer is
// inside, so readers never block, never allocate and never see a torn record;
// they either validate the sequence after reading or fall back to the standard
// library. Every access is atomic, so the race detector has nothing to flag.
// The zero value is ready to use.
//
// A record is keyed by (unix second, *time.Location, layout identity) and the
// zone (offset and abbreviation) the location showed at publish. The zone is a
// function of that instant and location, so it is constant within the second,
// but a *time.Location can be overwritten in place (*loc = *time.FixedZone(..)),
// which the pointer alone cannot see. A hit therefore re-reads the location's
// current zone and compares it with the published one; the abbreviation is
// compared by string data pointer and length, which the cache holds so it
// cannot be reused for different text. A location returning an equal name from
// a different allocation is only a harmless miss, as for the layout, which is
// keyed the same way: strings are immutable, so equal identity means equal
// bytes.
type secondTimeCache struct {
	loc    atomic.Pointer[time.Location]
	layout atomic.Pointer[byte]
	zname  atomic.Pointer[byte] // data of the zone abbreviation published with the record
	seq    atomic.Uint64
	sec    atomic.Int64
	zoff   atomic.Int64  // zone offset in seconds east of UTC, published with the record
	meta   atomic.Uint64 // layout length | prefix length<<16 | suffix length<<24 | mode<<32 | zone name length<<40 | zone name unused<<56
	text   [tsCacheWords]atomic.Uint64
	// misses counts misses for a different location or an older second, so one
	// far-future or out-of-order timestamp cannot disable the cache for good.
	misses atomic.Uint32
}

const (
	tsCacheWords = 8
	tsCacheBytes = tsCacheWords * 8
	// tsRecoverEvery is how many stale-second misses pass before one replaces
	// the cached record regardless.
	tsRecoverEvery = 64
)

// Cache modes. Zero is deliberately invalid so a never-written record cannot
// match anything.
const (
	tsModeWhole uint64 = iota + 1 // the layout has no fractional seconds: cache the whole string
	tsModeNano                    // layout is RFC3339Nano: cache RFC3339, splice nanoseconds before the zone
	tsModeNone                    // layout cannot be split safely: always format with the standard library
)

// layoutSecondStable reports whether layout has no fractional-second element,
// so its output is constant for a given (second, location). Conservative: any
// '.' or ',' followed by '0' or '9' counts as fractional, which is a superset
// of what time.Format treats as one.
func layoutSecondStable(layout string) bool {
	for i := 0; i+1 < len(layout); i++ {
		if (layout[i] == '.' || layout[i] == ',') && (layout[i+1] == '0' || layout[i+1] == '9') {
			return false
		}
	}
	return true
}

func classifyLayout(layout string) uint64 {
	switch {
	case layout == time.RFC3339Nano:
		return tsModeNano
	case layoutSecondStable(layout):
		return tsModeWhole
	default:
		return tsModeNone
	}
}

// appendNanoTrimmed appends the fractional second exactly as RFC3339Nano
// writes it: nothing for zero, otherwise '.' and nine digits with trailing
// zeros removed.
func appendNanoTrimmed(b []byte, ns int) []byte {
	if ns == 0 {
		return b
	}
	var d [10]byte
	d[0] = '.'
	for i := 9; i >= 1; i-- {
		d[i] = byte('0' + ns%10)
		ns /= 10
	}
	n := 10
	for d[n-1] == '0' {
		n--
	}
	return append(b, d[:n]...)
}

// write appends t, shown in loc, formatted with layout, to buf. Output is
// byte-identical to t.In(loc).AppendFormat(.., layout).
func (c *secondTimeCache) write(buf *bytes.Buffer, t time.Time, loc *time.Location, layout string) {
	buf.Write(c.appendTime(buf.AvailableBuffer(), t, loc, layout))
}

// appendTime appends t, shown in loc, formatted with layout, to b. loc must be
// non-nil, as for Time.In.
func (c *secondTimeCache) appendTime(b []byte, t time.Time, loc *time.Location, layout string) []byte {
	sec := t.Unix()
	lp := unsafe.StringData(layout)
	s := c.seq.Load()
	cachedLayout := c.layout.Load()
	meta := c.meta.Load()
	hit := s&1 == 0 && cachedLayout == lp && int(meta&0xffff) == len(layout)
	if hit {
		switch meta >> 32 & 0xff {
		case tsModeNone:
			if c.seq.Load() == s {
				return t.In(loc).AppendFormat(b, layout)
			}
		case tsModeWhole, tsModeNano:
			if c.sec.Load() == sec && c.loc.Load() == loc {
				zn, zo := t.In(loc).Zone()
				var txt [tsCacheBytes]byte
				pl, zl := int(meta>>16&0xff), int(meta>>24&0xff)
				for i := 0; i*8 < pl+zl && i < tsCacheWords; i++ {
					binary.LittleEndian.PutUint64(txt[i*8:], c.text[i].Load())
				}
				zoneSame := c.zoneIs(meta, zn, zo)
				if c.seq.Load() == s {
					if zoneSame {
						b = append(b, txt[:pl]...)
						if meta>>32&0xff == tsModeNano {
							b = appendNanoTrimmed(b, t.Nanosecond())
						}
						return append(b, txt[pl:pl+zl]...)
					}
					// The location was overwritten in place since publish: the
					// record is stale, so replace it now rather than waiting
					// for the periodic recovery miss.
					hit = false
				}
			}
		}
	}
	return c.miss(b, t, loc, layout, s, sec, hit)
}

// miss formats with the standard library and, when the record is stale,
// publishes the result for the rest of the second. Only a newer second
// replaces a record for the same layout, so out-of-order timestamps cost what
// they cost without the cache.
//
// A layout whose output does not fit the record is formatted straight into the
// destination, so the miss never grows a scratch buffer on the heap, and is
// recorded as uncacheable (even if a shorter output of the same layout was
// cached): output that varies in length around the record size would otherwise
// alternate between fitting and not, allocating on every overflowing line.
func (c *secondTimeCache) miss(b []byte, t time.Time, loc *time.Location, layout string, s uint64, sec int64, sameLayout bool) []byte {
	mode := classifyLayout(layout)
	switch mode {
	case tsModeNone:
		c.publishNone(s, layout)
		return t.In(loc).AppendFormat(b, layout)
	case tsModeNano:
		return c.missNano(b, t, loc, layout, s, sec, sameLayout)
	}

	start := len(b)
	lt := t.In(loc)
	b = lt.AppendFormat(b, layout)
	full := b[start:]
	zn, zo := lt.Zone()
	switch {
	case len(full) > tsCacheBytes:
		// A printed abbreviation longer than the record lands here too, so a
		// name too long to store is never published.
		c.publishNone(s, layout)
	case s&1 == 0 && c.shouldPublish(sec, sameLayout):
		c.publish(s, sec, loc, layout, mode, full, len(full), 0, zn, zo)
	}
	return b
}

// missNano is miss for RFC3339Nano: the RFC3339 text is formatted into a stack
// scratch (it is a few dozen bytes for any representable year) so the
// nanoseconds can be spliced before the zone.
func (c *secondTimeCache) missNano(b []byte, t time.Time, loc *time.Location, layout string, s uint64, sec int64, sameLayout bool) []byte {
	var scratch [tsCacheBytes]byte
	lt := t.In(loc)
	full := lt.AppendFormat(scratch[:0], time.RFC3339)
	pl := rfc3339ZoneStart(full)
	zl := len(full) - pl
	zn, zo := lt.Zone()

	switch {
	case len(full) > tsCacheBytes || zl > 0xff:
		c.publishNone(s, layout)
	case s&1 == 0 && c.shouldPublish(sec, sameLayout):
		c.publish(s, sec, loc, layout, tsModeNano, full, pl, zl, zn, zo)
	}

	b = append(b, full[:pl]...)
	b = appendNanoTrimmed(b, t.Nanosecond())
	return append(b, full[pl:]...)
}

// shouldPublish reports whether a missed second should replace the record: a
// different layout always does, the same layout only for a newer second or on
// the periodic recovery miss.
func (c *secondTimeCache) shouldPublish(sec int64, sameLayout bool) bool {
	return !sameLayout || sec > c.sec.Load() || c.misses.Add(1)%tsRecoverEvery == 0
}

// rfc3339ZoneStart returns where the zone suffix of an RFC3339 text begins:
// "Z" or a signed hh:mm whose hour field widens past two digits for offsets of
// 100h or more, so its length cannot be assumed. The time-of-day part holds no
// sign, so the last 'Z', '+' or '-' is the zone's.
func rfc3339ZoneStart(full []byte) int {
	for i := len(full) - 1; i >= 0; i-- {
		if c := full[i]; c == 'Z' || c == '+' || c == '-' {
			return i
		}
	}
	return len(full)
}

// zoneIs reports whether the zone a location shows now (name, off) is the one
// published with the record described by meta.
//
// A layout that never prints the abbreviation (RFC3339 and RFC3339Nano show
// only the offset) is published with the unused flag, and a hit compares the
// offset alone. That keeps an abbreviation the record cannot hold (longer than
// 0xffff bytes) from disabling the cache, and an in-place overwrite that only
// renames the zone is correctly a hit, since the text cannot differ.
func (c *secondTimeCache) zoneIs(meta uint64, name string, off int) bool {
	if c.zoff.Load() != int64(off) {
		return false
	}
	if meta>>56&1 != 0 {
		return true
	}
	return int(meta>>40&0xffff) == len(name) &&
		(len(name) == 0 || c.zname.Load() == unsafe.StringData(name))
}

// layoutShowsZoneName reports whether layout prints the zone abbreviation;
// every other zone element prints the offset. An "MST" is the zone element
// unless it follows a 'P': the standard library scans left to right and reads
// "PM" first, so in "PMST" the "MST" is a literal "ST" after the meridian.
func layoutShowsZoneName(layout string) bool {
	for from := 0; ; {
		i := strings.Index(layout[from:], "MST")
		if i < 0 {
			return false
		}
		i += from
		if i == 0 || layout[i-1] != 'P' {
			return true
		}
		from = i + 1
	}
}

func (c *secondTimeCache) publish(s uint64, sec int64, loc *time.Location, layout string, mode uint64, full []byte, pl, zl int, zname string, zoff int) {
	var nameUnused uint64
	if mode == tsModeNano || !layoutShowsZoneName(layout) {
		zname, nameUnused = "", 1
	}
	if len(zname) > 0xffff {
		// The length would spill into the flag bits. A kept name is one the
		// layout prints, so it is inside full and miss never gets here with one
		// this long; this keeps the record honest if that ever changes.
		c.publishNone(s, layout)
		return
	}
	if !c.seq.CompareAndSwap(s, s+1) {
		return
	}
	var txt [tsCacheBytes]byte
	copy(txt[:], full)
	c.sec.Store(sec)
	c.loc.Store(loc)
	c.layout.Store(unsafe.StringData(layout))
	c.zname.Store(unsafe.StringData(zname))
	c.zoff.Store(int64(zoff))
	for i := range c.text {
		c.text[i].Store(binary.LittleEndian.Uint64(txt[i*8:]))
	}
	c.meta.Store(uint64(len(layout)&0xffff) | uint64(pl)<<16 | uint64(zl)<<24 | mode<<32 | uint64(len(zname))<<40 | nameUnused<<56) //nolint:gosec // pl and zl are bounded by the callers' fits checks, the layout length is masked and the name length is checked above
	c.seq.Store(s + 2)
}

func (c *secondTimeCache) publishNone(s uint64, layout string) {
	if s&1 != 0 || !c.seq.CompareAndSwap(s, s+1) {
		return
	}
	c.layout.Store(unsafe.StringData(layout))
	c.meta.Store(uint64(len(layout)&0xffff) | tsModeNone<<32)
	c.seq.Store(s + 2)
}
