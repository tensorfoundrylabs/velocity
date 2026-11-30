package velocity

import (
	"bytes"
	"encoding/binary"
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
// A record is keyed by (unix second, *time.Location, layout identity). The
// offset and zone abbreviation are functions of that instant and location, so
// they are constant within the second. The location pointer is held by the
// cache, which keeps it from being reused for a different zone while cached.
// The layout is keyed by string data pointer and length: strings are
// immutable, so equal identity means equal bytes, and a different pointer
// with equal bytes is only a harmless miss.
type secondTimeCache struct {
	loc    atomic.Pointer[time.Location]
	layout atomic.Pointer[byte]
	seq    atomic.Uint64
	sec    atomic.Int64
	meta   atomic.Uint64 // layout length | prefix length<<16 | suffix length<<24 | mode<<32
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
		switch meta >> 32 {
		case tsModeNone:
			if c.seq.Load() == s {
				return t.In(loc).AppendFormat(b, layout)
			}
		case tsModeWhole, tsModeNano:
			if c.sec.Load() == sec && c.loc.Load() == loc {
				var txt [tsCacheBytes]byte
				pl, zl := int(meta>>16&0xff), int(meta>>24&0xff)
				for i := 0; i*8 < pl+zl && i < tsCacheWords; i++ {
					binary.LittleEndian.PutUint64(txt[i*8:], c.text[i].Load())
				}
				if c.seq.Load() == s {
					b = append(b, txt[:pl]...)
					if meta>>32 == tsModeNano {
						b = appendNanoTrimmed(b, t.Nanosecond())
					}
					return append(b, txt[pl:pl+zl]...)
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
	b = t.In(loc).AppendFormat(b, layout)
	full := b[start:]
	switch {
	case len(full) > tsCacheBytes:
		c.publishNone(s, layout)
	case s&1 == 0 && c.shouldPublish(sec, sameLayout):
		c.publish(s, sec, loc, layout, mode, full, len(full), 0)
	}
	return b
}

// missNano is miss for RFC3339Nano: the RFC3339 text is formatted into a stack
// scratch (it is a few dozen bytes for any representable year) so the
// nanoseconds can be spliced before the zone.
func (c *secondTimeCache) missNano(b []byte, t time.Time, loc *time.Location, layout string, s uint64, sec int64, sameLayout bool) []byte {
	var scratch [tsCacheBytes]byte
	full := t.In(loc).AppendFormat(scratch[:0], time.RFC3339)
	pl := rfc3339ZoneStart(full)
	zl := len(full) - pl

	switch {
	case len(full) > tsCacheBytes || zl > 0xff:
		c.publishNone(s, layout)
	case s&1 == 0 && c.shouldPublish(sec, sameLayout):
		c.publish(s, sec, loc, layout, tsModeNano, full, pl, zl)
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

func (c *secondTimeCache) publish(s uint64, sec int64, loc *time.Location, layout string, mode uint64, full []byte, pl, zl int) {
	if !c.seq.CompareAndSwap(s, s+1) {
		return
	}
	var txt [tsCacheBytes]byte
	copy(txt[:], full)
	c.sec.Store(sec)
	c.loc.Store(loc)
	c.layout.Store(unsafe.StringData(layout))
	for i := range c.text {
		c.text[i].Store(binary.LittleEndian.Uint64(txt[i*8:]))
	}
	c.meta.Store(uint64(len(layout)&0xffff) | uint64(pl)<<16 | uint64(zl)<<24 | mode<<32) //nolint:gosec // pl and zl are bounded by the fits check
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
