package velocity

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// JSONWriter emits structured JSON records. Its field order is hand-chosen,
// not betteralign-sorted: async sits immediately after out so the sync
// path's nil check on it shares the hot cache line. With the pointer
// elsewhere the check cost the parallel structured path a measured ~5%.
type JSONWriter struct { // betteralign:ignore
	out io.Writer
	// async, when non-nil, routes completed records through a bounded queue
	// drained by one goroutine so callers never wait on the write syscall.
	// Set once at construction and read-only afterwards. A nil check on the
	// sync path is its only cost.
	async *jsonAsync

	jsonPool  sync.Pool
	closeErr  error
	closeDone chan struct{}

	// inFlight tracks admitted write cycles so Close drains calls that are
	// still formatting (a Stringer, Error or Any marshal can block or reenter)
	// rather than rejecting their bytes mid-flight. Same pattern as
	// ConsoleWriter; see the F2 finding in the finish review.
	inFlight sync.WaitGroup

	// Family close lifecycle for direct Close callers, mirroring MultiWriter
	// and ConsoleWriter: concurrent Closes wait for the same completed drain
	// and return the same recorded closeErr (WP2 contract).
	closeOnce   sync.Once
	writeErrors atomic.Uint64
	lostRecords atomic.Uint64
	mu          sync.Mutex
	closed      bool
}

// LostRecordCount reports how many records were not fully accepted by writes
// to the underlying structured output that returned an error. Unlike
// WriteErrorCount it counts every such record in a failed batch, so it is the
// figure to alert on. Records are never re-queued after a failed write. If the
// sink reports how many bytes it wrote before failing, the whole records within
// that count are delivered and not counted, and a record it accepted only
// partway is counted; a sink that reports 0 loses the whole batch. Safe to call
// concurrently.
func (w *JSONWriter) LostRecordCount() uint64 {
	if w == nil {
		return 0
	}
	return w.lostRecords.Load()
}

// WriteErrorCount reports how many writes to the underlying structured output
// returned an error. A failed batch counts once; see LostRecordCount for the
// records it carried. Safe to call concurrently.
func (w *JSONWriter) WriteErrorCount() uint64 {
	if w == nil {
		return 0
	}
	return w.writeErrors.Load()
}

func (w *JSONWriter) asyncWriteErrorCounter() *atomic.Uint64 {
	if w.async != nil {
		return &w.writeErrors
	}
	return nil
}

// writeOutput writes p, which holds the given number of newline-terminated JSON
// records. A failed write counts once as an error. Every record the sink did not
// fully accept is lost: records minus the newlines within the n bytes it reports
// written (a record accepted only partway is lost). A sink that reports 0 bytes
// on failure therefore loses the whole batch: a failed batch of 64 is one error
// and 64 lost records.
func (w *JSONWriter) writeOutput(p []byte, records int) error {
	n, err := w.out.Write(p)
	if err != nil {
		w.writeErrors.Add(1)
		n = max(0, min(n, len(p)))
		lost := max(0, records-bytes.Count(p[:n], newlineByte))
		w.lostRecords.Add(uint64(lost)) // #nosec G115 -- lost is a non-negative batch count
	}
	return err
}

// admit is the admission critical section: the closed check and the in-flight
// registration happen under one mutex acquisition, so Close can never slip
// between them. Returns false when the writer is closed.
func (w *JSONWriter) admit() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return false
	}
	w.inFlight.Add(1)
	return true
}

func NewJSONWriter(out io.Writer) *JSONWriter {
	w := &JSONWriter{
		out: out,
	}
	w.jsonPool.New = func() any { return bytes.NewBuffer(make([]byte, 0, bufMediumSize)) }
	return w
}

// getJSONBuffer retains each JSON buffer up to 32 KiB. This keeps common
// structured records reusable without retaining exceptional input.
func (w *JSONWriter) getJSONBuffer() *bytes.Buffer {
	buf, ok := w.jsonPool.Get().(*bytes.Buffer)
	if !ok || buf == nil {
		buf = bytes.NewBuffer(make([]byte, 0, bufMediumSize))
	}
	buf.Reset()
	return buf
}

func (w *JSONWriter) putJSONBuffer(buf *bytes.Buffer) {
	if buf != nil && buf.Cap() <= bufXLargeSize {
		w.jsonPool.Put(buf)
	}
}

// jsonBuf is the JSON encoder's output: a plain slice appended to directly.
// bytes.Buffer.Write/WriteByte carry growth and bookkeeping checks on every
// call, which was a visible share of a steady record. It starts as the spare
// capacity of a pooled bytes.Buffer (see newJSONBuf), so the pool, its sizing
// and its oversize-drop rule are unchanged. It is unexported and never shared:
// BytesBuffer keeps its own behaviour for the console writers.
type jsonBuf struct{ b []byte }

func newJSONBuf(raw *bytes.Buffer) *jsonBuf { return &jsonBuf{b: raw.AvailableBuffer()} }

func (j *jsonBuf) writeByte(c byte)     { j.b = append(j.b, c) }
func (j *jsonBuf) writeString(s string) { j.b = append(j.b, s...) }
func (j *jsonBuf) write(p []byte)       { j.b = append(j.b, p...) }

func (j *jsonBuf) writeInt(i int64) {
	var tmp [20]byte
	n := formatInt(tmp[:], i)
	j.b = append(j.b, tmp[:n]...)
}

// commit stores the encoded record in raw so raw.Bytes() is the record. It
// is needed for the async queue (items carry a *bytes.Buffer) and when the
// record outgrew raw's storage. When the record itself does not fit raw the
// grown array is adopted rather than copied into raw, which would allocate a
// second array of the same size; the pool then keeps the larger capacity
// exactly as a growing bytes.Buffer would have. raw must be empty to adopt, so
// no earlier content is dropped. A record that fits raw is written into raw's
// own array even when the encoder grew its slice past it (json.Compact
// reserves room for its whole input, so a small record can sit in a huge
// array): adopting that array would hand the pool a new one per write.
//
// append rounds a growing array up to a size class, so a record that fits in
// bufXLargeSize can still land in an array larger than it (28672 grows to
// 40960, skipping 32768). Adopting such an array as is would put it over the
// pool's retention cap and make every later write of that size grow from
// scratch, so such a record is copied once into an array of exactly
// bufXLargeSize. Clipping the capacity with a full-slice expression is not
// enough: the slice keeps the whole backing array alive, so a 30 KiB record
// would pin 40 KiB and a padded json.Marshaler value (json.Compact reserves
// room for its whole input) could pin megabytes behind a 32 KiB capacity. The
// copy runs only when the record does not fit the pooled buffer, so not on a
// warm path whose pooled buffer already holds the record. A record over bufXLargeSize is not
// copied down: it is adopted at its own capacity, which an async queue slot
// holds until delivery and which can exceed the record's length.
func (j *jsonBuf) commit(raw *bytes.Buffer) {
	if raw.Len() == 0 && cap(j.b) > raw.Cap() && len(j.b) > raw.Cap() {
		b := j.b
		if cap(b) > bufXLargeSize && len(b) <= bufXLargeSize {
			b = append(make([]byte, 0, bufXLargeSize), b...)
		}
		*raw = *bytes.NewBuffer(b)
		return
	}
	raw.Write(j.b)
}

// releaseJSONBuf returns raw to the pool after a synchronous write. A record that
// outgrew raw is committed first so the grown storage is what the pool sees,
// and is dropped without the copy when it is already beyond the retention cap:
// a record that does not fit in bufXLargeSize. raw itself is then still the
// untouched pooled buffer (the encoder appended into a different array), so it
// goes back rather than being lost for the next write to reallocate.
func (w *JSONWriter) releaseJSONBuf(buf *jsonBuf, raw *bytes.Buffer) {
	if cap(buf.b) > raw.Cap() {
		if len(buf.b) > bufXLargeSize {
			w.putJSONBuffer(raw)
			return
		}
		buf.commit(raw)
	}
	w.putJSONBuffer(raw)
}

// jsonFieldPrefix holds the leading With fields whose JSON does not depend on
// sink trust or mutable data. Only the logger's own JSON writer gets the prefix.
type jsonFieldPrefix struct {
	encoded    string
	fieldCount int
}

// jsonPrefixCache lazily builds a Logger's jsonFieldPrefix. Building it in
// With made every child pay for encoding even when it never logged through
// JSON, and building it on the first write made a create-and-write-once child
// (FromContext, WithRequest off a root) slower than having no cache at all:
// the prefix and its string are two allocations that one write never repays.
// Building also costs more than it saves for a child that logs only a couple of
// records (measured: a child writing twice ran 6% slower than no cache at all),
// so the first prefixBuildAfter-1 writes do no prefix building and the cache is
// built on write number prefixBuildAfter. The zero value is ready: with no base
// fields the prefix is empty.
//
// Two costs are accepted, both one-time and bounded. Writers racing at the
// build threshold may each build (one to three builds in a 32-writer burst);
// the results are identical and the last store wins. And Detailed of a parent
// that has not built yet builds its own copy later (two allocations).
type jsonPrefixCache struct {
	built atomic.Pointer[jsonFieldPrefix]
	// seed is the nearest ancestor's already-encoded prefix and seedLen the
	// number of base fields that ancestor held. Only consulted while built is
	// nil, so it is written once, before the Logger is published.
	seed    *jsonFieldPrefix
	seedLen int32
	// state packs two small counters into one word so the cache stays within
	// one Logger size class: structured writes made before built was set (low
	// half; racing writers may both take the allocation-free path, which is
	// merely uncached, so no ordering is needed) and With calls made on this
	// logger (high half; see noteChild). Both stop being touched once built is
	// set, and neither passes a handful before then, so neither half overflows.
	state atomic.Uint32
}

const prefixChildUnit = 1 << 16

// inherit points the cache at the parent's encoded prefix. If the parent has
// not built its own yet, its seed is passed down so a chain of With calls
// still reuses the first encoded ancestor.
func (c *jsonPrefixCache) inherit(parent *jsonPrefixCache, parentLen int) {
	if p := parent.built.Load(); p != nil {
		c.seed, c.seedLen = p, int32(parentLen) // #nosec G115 -- base field counts are tiny
		return
	}
	c.seed, c.seedLen = parent.seed, parent.seedLen
}

// share copies a parent's state for a child holding identical base fields.
func (c *jsonPrefixCache) share(parent *jsonPrefixCache) {
	c.built.Store(parent.built.Load())
	c.seed, c.seedLen = parent.seed, parent.seedLen
}

// noteChild runs when With derives a child from l. A service logger built with
// With and used only to spawn per-request children never writes directly, so
// its own write count never builds its prefix and no child would be seeded.
// The prefixBuildAfter-th child is the evidence of fan-out: build l's prefix
// then, once, so every later child inherits it for free. A request-scoped
// parent that spawns only a couple of children never pays for the build
// (measured: building on the second child cost such a parent two allocations).
func (l *Logger) noteChild() {
	if l.jsonWriter == nil || len(l.baseFields) == 0 || l.jsonPrefix.built.Load() != nil {
		return
	}
	if l.jsonPrefix.state.Add(prefixChildUnit)>>16 == prefixBuildAfter {
		l.buildPrefix()
	}
}

// prefixBuildAfter is the write number on which a logger builds its prefix
// cache. Seeded children only encode their own new fields, which saves tens of
// nanoseconds per write against roughly a hundred and fifty to build (two
// allocations), so a child needs a handful of writes to repay it.
const prefixBuildAfter = 4

// structuredPrefix returns the logger's JSON prefix, never nil. Steady state is
// one atomic load with no allocation. The named-result shape keeps the inline
// cost at the budget of 80 (checked with -gcflags=-m=2, so keep it tight); the plain
// early-return form costs 81 and every write would pay a call.
func (l *Logger) structuredPrefix() (p *jsonFieldPrefix) {
	if p = l.jsonPrefix.built.Load(); p == nil {
		p = l.structuredPrefixSlow()
	}
	return p
}

// noPrefix is returned, by pointer, when a logger has nothing cached.
var noPrefix = &jsonFieldPrefix{}

// structuredPrefixSlow handles writes before the cache exists. Early writes
// return the inherited seed as is, which is a valid partial prefix:
// writeJSONFields encodes the fields after fieldCount live. With no seed they
// are uncached. Write number prefixBuildAfter encodes whatever the seed did not
// cover and caches the result. Concurrent builders may each encode; the
// results are identical and the last store wins.
func (l *Logger) structuredPrefixSlow() *jsonFieldPrefix {
	if len(l.baseFields) == 0 || l.jsonWriter == nil {
		return noPrefix
	}
	c := &l.jsonPrefix
	if c.state.Add(1)&(prefixChildUnit-1) < prefixBuildAfter {
		if c.seed != nil {
			return c.seed
		}
		return noPrefix
	}
	return l.buildPrefix()
}

// buildPrefix encodes the logger's prefix, extending the seed when it has one,
// and caches it.
func (l *Logger) buildPrefix() *jsonFieldPrefix {
	c := &l.jsonPrefix
	var p *jsonFieldPrefix
	if s := c.seed; s != nil && s.fieldCount == int(c.seedLen) && int(c.seedLen) <= len(l.baseFields) {
		e := l.jsonWriter.encodeFieldPrefix(s.encoded, int(c.seedLen), l.baseFields)
		p = &e
	} else if s != nil && s.fieldCount < int(c.seedLen) {
		// The ancestor stopped at a non-cacheable field; the fields after it
		// stay uncached for every descendant, so its prefix is still the answer.
		p = s
	} else {
		e := l.jsonWriter.encodeFieldPrefix("", 0, l.baseFields)
		p = &e
	}
	c.built.Store(p)
	return p
}

// encodeFieldPrefix encodes fields[from:] after head (the already-encoded JSON
// for fields[:from]) until it meets a field whose JSON depends on sink trust or
// mutable data.
func (w *JSONWriter) encodeFieldPrefix(head string, from int, fields []Field) jsonFieldPrefix {
	// A pooled buffer, not a stack scratch array: appending through jsonBuf's
	// methods moves a stack array to the heap, which cost the cold build an
	// allocation.
	raw := w.getJSONBuffer()
	buf := newJSONBuf(raw)
	buf.writeString(head)
	n := len(fields)
	for i := from; i < len(fields) && n == len(fields); i++ {
		f := fields[i]
		switch f.Type {
		case FieldTypeString, FieldTypeInt, FieldTypeInt64, FieldTypeUint64, FieldTypeFloat64,
			FieldTypeBool, FieldTypeDuration:
			w.writeJSONField(buf, f, false, redactedMark)
		default:
			// Leave this field and the remaining fields in their original order.
			n = i
		}
	}
	p := jsonFieldPrefix{encoded: string(buf.b), fieldCount: n}
	w.releaseJSONBuf(buf, raw)
	return p
}

func (w *JSONWriter) writeJSONField(buf *jsonBuf, f Field, trusted bool, redactionMark string) {
	buf.writeByte(',')
	w.writeJSONString(buf, f.Key)
	buf.writeByte(':')
	w.writeJSONFieldValueSecure(buf, f, trusted, redactionMark)
}

func (w *JSONWriter) writeJSONFields(buf *jsonBuf, fields []Field, prefix *jsonFieldPrefix, skip FieldType, trusted bool, redactionMark string) {
	// Invariant: when a prefix is supplied, fields begins with the logger's
	// baseFields, which is what the prefix encoded. Logger merges them in that
	// order on every path. A shorter slice means a caller broke that, so emit
	// the fields as given rather than slice out of range or drop the prefix's
	// stale claim.
	if prefix != nil && prefix.fieldCount != 0 && prefix.fieldCount <= len(fields) {
		buf.writeString(prefix.encoded)
		fields = fields[prefix.fieldCount:]
	}
	for _, f := range fields {
		if skip != FieldTypeUnknown && f.Type == skip {
			continue // Dedicated group and continuation writers already emitted the payload.
		}
		w.writeJSONField(buf, f, trusted, redactionMark)
	}
}

func (w *JSONWriter) Write(e *Entry) error {
	// JSON writer is never trusted — always redact.
	return w.WriteSecure(e, false, "[REDACTED]")
}

// WriteStatus emits a status-aware JSON line. The StatusKind is serialised as
// a "status" field with a lowercase value (e.g. "ok", "fail"). All other fields
// are serialised normally via WriteSecure. The badge text is never embedded in
// the message — JSON consumers must read the "status" field.
func (w *JSONWriter) WriteStatus(e *Entry) error {
	return w.WriteStatusSecure(e, false, "[REDACTED]")
}

// WriteStatusSecure is the trust-aware JSON status write path.
func (w *JSONWriter) WriteStatusSecure(e *Entry, trusted bool, redactionMark string) error {
	return w.writeStatusSecure(e, trusted, redactionMark, nil)
}

func (w *JSONWriter) writeStatusSecure(e *Entry, trusted bool, redactionMark string, prefix *jsonFieldPrefix) error {
	if !w.admit() {
		return ErrWriterClosed
	}
	defer w.inFlight.Done()

	rawBuf := w.getJSONBuffer()
	buf := newJSONBuf(rawBuf)

	w.formatJSONStatusSecure(buf, e, trusted, redactionMark, prefix)

	// Append the newline inside the buffer so a single Write call emits a complete
	// line — halving the number of syscalls per entry versus a separate Write(newlineByte).
	buf.writeByte('\n')

	if w.async != nil {
		buf.commit(rawBuf)
		w.enqueueAsync(rawBuf, e.Level == LevelFatal)
		return nil
	}
	w.mu.Lock()
	err := w.writeOutput(buf.b, 1)
	w.mu.Unlock()
	w.releaseJSONBuf(buf, rawBuf)
	if err != nil {
		return fmt.Errorf("json write failed: %w", err)
	}
	return nil
}

func (w *JSONWriter) formatJSONStatusSecure(buf *jsonBuf, e *Entry, trusted bool, redactionMark string, prefix *jsonFieldPrefix) {
	w.writeJSONHeader(buf, e)

	// Emit the status field before message so consumers can filter without parsing.
	buf.writeString(`,"status":`)
	w.writeJSONString(buf, e.statusKind.statusJSONValue())

	buf.writeString(`,"message":`)
	msg := applySecureTags(e.Message, e.maybeSecure, trusted, redactionMark)
	w.writeJSONString(buf, msg)

	w.writeJSONCaller(buf, e)

	w.writeJSONFields(buf, e.Fields, prefix, FieldTypeUnknown, trusted, redactionMark)

	buf.writeByte('}')
}

// WriteGroup emits a JSON entry for a Logger.Group call.
// The entry message is the plain header string "msg (N)"; the structured fields
// "count" (int) and "items" (string array, markers stripped) are added.
func (w *JSONWriter) WriteGroup(e *Entry, items []GroupItem) error {
	return w.WriteGroupSecure(e, items, false, "[REDACTED]")
}

// WriteGroupSecure is the trust-aware group JSON write path.
func (w *JSONWriter) WriteGroupSecure(e *Entry, items []GroupItem, trusted bool, redactionMark string) error {
	return w.writeGroupSecure(e, items, trusted, redactionMark, nil)
}

func (w *JSONWriter) writeGroupSecure(e *Entry, items []GroupItem, trusted bool, redactionMark string, prefix *jsonFieldPrefix) error {
	if !w.admit() {
		return ErrWriterClosed
	}
	defer w.inFlight.Done()

	rawBuf := w.getJSONBuffer()
	buf := newJSONBuf(rawBuf)

	w.formatJSONGroupSecure(buf, e, items, trusted, redactionMark, prefix)
	buf.writeByte('\n')

	if w.async != nil {
		buf.commit(rawBuf)
		w.enqueueAsync(rawBuf, e.Level == LevelFatal)
		return nil
	}
	w.mu.Lock()
	err := w.writeOutput(buf.b, 1)
	w.mu.Unlock()
	w.releaseJSONBuf(buf, rawBuf)
	if err != nil {
		return fmt.Errorf("json write failed: %w", err)
	}
	return nil
}

func (w *JSONWriter) formatJSONGroupSecure(buf *jsonBuf, e *Entry, items []GroupItem, trusted bool, redactionMark string, prefix *jsonFieldPrefix) {
	w.writeJSONHeader(buf, e)

	// Emit message without the " (N)" suffix — the count field carries that.
	buf.writeString(`,"message":`)
	// Strip the " (N)" suffix from the composite message so the JSON message is clean.
	msg := applySecureTags(e.Message, e.maybeSecure, trusted, redactionMark)
	// groupMsgWithCount always appends " (N)"; strip it back out for the JSON message.
	if idx := strings.LastIndex(msg, " ("); idx >= 0 {
		msg = msg[:idx]
	}
	w.writeJSONString(buf, msg)

	w.writeJSONCaller(buf, e)

	// Count and items array: markers are visual-only, JSON carries only text.
	buf.writeByte(',')
	w.writeJSONString(buf, groupCountKey)
	buf.writeByte(':')
	var tmp [20]byte
	n := formatInt(tmp[:], int64(len(items)))
	buf.write(tmp[:n])

	buf.writeByte(',')
	w.writeJSONString(buf, groupItemsKey)
	buf.writeByte(':')
	buf.writeByte('[')
	for i, item := range items {
		if i > 0 {
			buf.writeByte(',')
		}
		// Item text gets the same secure-tag policy as the header message.
		w.writeJSONString(buf, applySecureTags(item.Text, e.maybeSecure, trusted, redactionMark))
	}
	buf.writeByte(']')

	w.writeJSONFields(buf, e.Fields, prefix, FieldTypeGroupItems, trusted, redactionMark)

	buf.writeByte('}')
}

// WriteSecure implements SecureWriter. trusted controls whether Secure field
// values are emitted as plaintext or as redactionMark. JSON writers are typically
// called with trusted=false; a trusted JSON sink (e.g. an internal audit log)
// can be registered via AddWriter with WriterTrusted().
func (w *JSONWriter) WriteSecure(e *Entry, trusted bool, redactionMark string) error {
	return w.writeSecure(e, trusted, redactionMark, nil)
}

func (w *JSONWriter) writeSecure(e *Entry, trusted bool, redactionMark string, prefix *jsonFieldPrefix) error {
	if !w.admit() {
		return ErrWriterClosed
	}
	defer w.inFlight.Done()

	rawBuf := w.getJSONBuffer()
	buf := newJSONBuf(rawBuf)

	// Format entirely outside the lock; entry is immutable at this point.
	w.formatJSONSecure(buf, e, trusted, redactionMark, prefix)
	buf.writeByte('\n')

	if w.async != nil {
		buf.commit(rawBuf)
		w.enqueueAsync(rawBuf, e.Level == LevelFatal)
		return nil
	}
	w.mu.Lock()
	err := w.writeOutput(buf.b, 1)
	w.mu.Unlock()
	w.releaseJSONBuf(buf, rawBuf)
	if err != nil {
		return fmt.Errorf("json write failed: %w", err)
	}
	return nil
}

func (w *JSONWriter) formatJSONSecure(buf *jsonBuf, e *Entry, trusted bool, redactionMark string, prefix *jsonFieldPrefix) {
	w.writeJSONHeader(buf, e)

	buf.writeString(`,"message":`)
	// Redact <secure> tags in message when untrusted; strip markers when trusted.
	msg := applySecureTags(e.Message, e.maybeSecure, trusted, redactionMark)
	w.writeJSONString(buf, msg)

	w.writeJSONCaller(buf, e)

	w.writeJSONFields(buf, e.Fields, prefix, FieldTypeUnknown, trusted, redactionMark)

	buf.writeByte('}')
}

// The metadata keys and Level.String labels are fixed ASCII. User strings
// such as the message, caller and field keys still go through writeJSONString.
func (*JSONWriter) writeJSONHeader(buf *jsonBuf, e *Entry) {
	buf.writeString(`{"timestamp":"`)
	buf.b = jsonTime.appendTime(buf.b, e.Time, e.Time.Location(), time.RFC3339Nano)
	buf.writeString(`","level":"`)
	buf.writeString(e.Level.String())
	buf.writeByte('"')
}

func (w *JSONWriter) writeJSONCaller(buf *jsonBuf, e *Entry) {
	if e.Caller == "" {
		return
	}
	buf.writeString(`,"caller":`)
	w.writeJSONString(buf, e.Caller)
	buf.writeString(`,"line":`)
	buf.writeInt(int64(e.Line))
}

// jsonTime caches the formatted second for every JSON record header timestamp
// in the process. Writers with different locations share it and only cost each
// other misses. Time field values do not use it: they are arbitrary instants,
// and one in a different second evicts the header's record on every line.
var jsonTime secondTimeCache

// writeJSONTime writes a quoted RFC3339Nano Time field value directly into
// buf. RFC3339Nano output is ASCII-safe, so JSON escaping is not needed.
func (*JSONWriter) writeJSONTime(buf *jsonBuf, t time.Time) {
	buf.writeByte('"')
	buf.b = t.AppendFormat(buf.b, time.RFC3339Nano)
	buf.writeByte('"')
}

// jsonHexDigits is the hex alphabet used for JSON \uXXXX control-character escaping.
const jsonHexDigits = "0123456789abcdef"

// jsonPlain marks the bytes copied through unescaped: everything from 0x20 to
// 0x7f except the quote and backslash. Control bytes need an escape and bytes
// from 0x80 start a multibyte sequence that must be validated. One table load
// per byte replaces the three comparisons of the run scan.
var jsonPlain = func() (t [256]bool) {
	for c := 0x20; c < utf8.RuneSelf; c++ {
		t[c] = c != '"' && c != '\\'
	}
	return t
}()

func (*JSONWriter) writeJSONString(buf *jsonBuf, s string) {
	buf.writeByte('"')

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
				buf.writeString(`\ufffd`)
				i++
			} else {
				buf.writeString(s[i : i+size])
				i += size
			}
			continue
		}

		// Plain printable ASCII is copied as one run rather than byte-by-byte;
		// the scan costs less than the per-byte WriteByte calls it replaces.
		if c >= 0x20 && c != '"' && c != '\\' {
			j := i + 1
			for j < len(s) && jsonPlain[s[j]] {
				j++
			}
			buf.writeString(s[i:j])
			i = j
			continue
		}

		switch c {
		case '"':
			buf.writeString(`\"`)
		case '\\':
			buf.writeString(`\\`)
		case '\n':
			buf.writeString(`\n`)
		case '\r':
			buf.writeString(`\r`)
		case '\t':
			buf.writeString(`\t`)
		case '\b':
			buf.writeString(`\b`)
		case '\f':
			buf.writeString(`\f`)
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
			buf.write(seq[:])
		}
		i++
	}

	buf.writeByte('"')
}

func (w *JSONWriter) writeJSONFieldValueSecure(buf *jsonBuf, f Field, trusted bool, redactionMark string) {
	switch f.Type {
	case FieldTypeSecure, FieldTypeSecureURL:
		if trusted && f.value != nil {
			w.writeJSONString(buf, (*secureValue)(f.value).plain)
		} else {
			// Emit the field-level redacted form (not the writer-level mark) so that
			// the URL form still shows e.g. "redis://user:[REDACTED]@host/db".
			if f.value != nil {
				w.writeJSONString(buf, (*secureValue)(f.value).redacted)
			} else {
				w.writeJSONString(buf, redactionMark)
			}
		}
		return
	case FieldTypeRedacted:
		// Unconditionally redacted — trust has no effect.
		w.writeJSONString(buf, redactionMark)
		return
	case FieldTypeTruncated:
		if f.value != nil {
			w.writeJSONString(buf, *(*string)(f.value))
		} else {
			w.writeJSONString(buf, "")
		}
		return
	default:
		w.writeJSONFieldValueCore(buf, f)
	}
}

func (w *JSONWriter) writeJSONFieldValueCore(buf *jsonBuf, f Field) {
	switch f.Type {
	case FieldTypeString:
		w.writeJSONString(buf, f.stringValue())

	case FieldTypeInt:
		buf.writeInt(f.num)

	case FieldTypeInt64:
		buf.writeInt(f.num)

	case FieldTypeUint64:
		// Stack-buffer form: strconv.FormatUint allocates for values >= 100.
		var tmp [20]byte
		n := formatUint(tmp[:], uint64(f.num)) //nolint:gosec // G115: field storage is bit-pattern int64, reinterpretation is the contract
		buf.write(tmp[:n])

	case FieldTypeFloat64:
		floatValue := math.Float64frombits(uint64(f.num)) //nolint:gosec // G115: bit-pattern reinterpretation, not value conversion

		switch {
		case math.IsNaN(floatValue):
			buf.writeString(`"NaN"`)
		case math.IsInf(floatValue, 1):
			buf.writeString(`"Infinity"`)
		case math.IsInf(floatValue, -1):
			buf.writeString(`"-Infinity"`)
		default:
			buf.b = strconv.AppendFloat(buf.b, floatValue, 'g', -1, 64)
		}

	case FieldTypeBool:
		if f.num != 0 {
			buf.writeString("true")
		} else {
			buf.writeString("false")
		}

	case FieldTypeTime:
		t := *(*time.Time)(f.value)
		w.writeJSONTime(buf, t)

	case FieldTypeDuration:
		d := time.Duration(f.num)
		w.writeJSONString(buf, d.String())

	case FieldTypeError:
		if f.value == nil {
			buf.writeString("null")
			break
		}
		err := *(*error)(f.value)
		if err == nil {
			buf.writeString("null")
		} else {
			w.writeJSONString(buf, err.Error())
		}

	case FieldTypeStringer:
		if f.value == nil {
			buf.writeString("null")
			break
		}
		s := *(*fmt.Stringer)(f.value)
		if s == nil {
			buf.writeString("null")
		} else {
			w.writeJSONString(buf, s.String())
		}

	case FieldTypeBytes:
		b := *(*[]byte)(f.value)
		buf.writeByte('"')

		const base64Table = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

		for i := 0; i < len(b); i += 3 {
			var a, b1, c byte
			a = b[i]
			if i+1 < len(b) {
				b1 = b[i+1]
			}
			if i+2 < len(b) {
				c = b[i+2]
			}

			buf.writeByte(base64Table[a>>2])
			buf.writeByte(base64Table[(a&0x03)<<4|b1>>4])

			if i+1 < len(b) {
				buf.writeByte(base64Table[(b1&0x0f)<<2|c>>6])
			} else {
				buf.writeByte('=')
			}

			if i+2 < len(b) {
				buf.writeByte(base64Table[c&0x3f])
			} else {
				buf.writeByte('=')
			}
		}

		buf.writeByte('"')

	case FieldTypeAny:
		w.writeJSONAnyValue(buf, f)

	case FieldTypeSecure, FieldTypeSecureURL, FieldTypeRedacted, FieldTypeTruncated:
		// Handled upstream by writeJSONFieldValueSecure before writeJSONFieldValueCore is called.

	case FieldTypeGroupItems, FieldTypeContinuationLines:
		// Typed slice fields are emitted by their dedicated write methods (WriteGroup,
		// WriteContinue). In the generic field path emit the element count so the JSON
		// remains valid without leaking the raw Go slice pointer.
		writeJSONSliceCount(buf, f)

	case FieldTypeUnknown:
		// Null prevents JSON parsing errors when field type cannot be determined
		buf.writeString("null")
	}
}

// writeJSONAnyValue preserves an arbitrary value as JSON, with this
// ladder: a json.Marshaler's explicit form wins when MarshalJSON succeeds
// (a structured error carrying MarshalJSON keeps its shape); a failing
// MarshalJSON falls through. An error then renders Error() as a JSON
// string, because json.Marshal only sees exported fields and would turn
// errors.New, fmt.Errorf and every runtime.Error, including recovered
// panics, into a message-less {}; this includes errors whose MarshalJSON
// failed. Otherwise json.Marshal runs, a Stringer whose marshaled form is
// {} renders String(), and anything else passes the marshaled bytes
// through. Marshaler and error are settled by type assertion before any
// marshal call so a plain error never pays json.Marshal's reflection cost.
// Typed nils render JSON null rather than calling a method on a nil
// receiver. A marshal error still produces valid JSON with an explicit
// diagnostic rather than corrupting the log stream.
func (w *JSONWriter) writeJSONAnyValue(buf *jsonBuf, f Field) {
	v := *(*any)(f.value)
	// Typed nils (a nil *T stored in the interface) pass the error and
	// Stringer assertions, and a pointer-receiver method dereferences nil and
	// panics inside the caller's log statement. The guard is deliberately
	// broader than the Error and Stringer field constructors' (which check
	// pointers only), and the value renders as JSON null.
	if isTypedNilAny(v) {
		buf.writeString("null")
		return
	}
	if m, ok := v.(json.Marshaler); ok {
		if raw, err := m.MarshalJSON(); err == nil && json.Valid(raw) {
			// MarshalJSON promises one valid JSON value, but custom marshalers
			// can return malformed or pretty-printed bytes. Validate before
			// adding them to the surrounding record, then compact so a single
			// log record remains a single JSON line. An invalid result follows
			// the normal fallback ladder below rather than corrupting the stream.
			// Compact appends in place when handed the slice back as a Buffer.
			cb := bytes.NewBuffer(buf.b)
			_ = json.Compact(cb, raw)
			buf.b = cb.Bytes()
			return
		}
	}
	if err, ok := v.(error); ok {
		w.writeJSONString(buf, err.Error())
		return
	}
	raw, mErr := json.Marshal(v)
	if mErr != nil {
		w.writeJSONString(buf, "<velocity: JSON marshal failed: "+mErr.Error()+">")
		return
	}
	if s, ok := v.(fmt.Stringer); ok && len(raw) == 2 && raw[0] == '{' && raw[1] == '}' {
		w.writeJSONString(buf, s.String())
		return
	}
	buf.write(raw)
}

// isTypedNilAny reports whether an Any value is a nil interface or an
// interface holding a nil pointer, map, slice or func: shapes whose methods
// would run on a nil receiver. reflect.Interface cannot appear here because
// reflect.ValueOf unwraps the interface before reporting a kind.
func isTypedNilAny(v any) bool {
	if v == nil {
		return true
	}
	switch rv := reflect.ValueOf(v); rv.Kind() {
	case reflect.Ptr, reflect.Map, reflect.Slice, reflect.Func:
		return rv.IsNil()
	default:
		return false
	}
}

// writeJSONSliceCount emits the element count for typed-slice fields (GroupItems,
// ContinuationLines) in the generic JSON field path. Dedicated write methods
// (WriteGroup, WriteContinue) emit the full structured representation; this is
// the fallback for additional writers that receive the field but don't specialise.
func writeJSONSliceCount(buf *jsonBuf, f Field) {
	if f.value == nil {
		buf.writeString("0")
		return
	}
	var count int
	switch f.Type { //nolint:exhaustive // only GroupItems and ContinuationLines are valid callers; default is unreachable
	case FieldTypeGroupItems:
		count = len(*(*[]GroupItem)(f.value))
	case FieldTypeContinuationLines:
		count = len(*(*[]string)(f.value))
	default:
		count = 0
	}
	var tmp [20]byte
	n := formatInt(tmp[:], int64(count))
	buf.write(tmp[:n])
}

// WriteContinue emits a JSON entry for a Logger.Continue call.
// The continuation lines are emitted as a "continuation" array. OSC 8 hyperlink
// escape sequences are stripped from each line — JSON consumers are aggregators
// that cannot render terminal control sequences and must not receive raw ESC bytes.
func (w *JSONWriter) WriteContinue(e *Entry, lines []string) error {
	return w.WriteContinueSecure(e, lines, false, "[REDACTED]")
}

// WriteContinueSecure is the trust-aware continuation JSON write path.
func (w *JSONWriter) WriteContinueSecure(e *Entry, lines []string, trusted bool, redactionMark string) error {
	return w.writeContinueSecure(e, lines, trusted, redactionMark, nil)
}

func (w *JSONWriter) writeContinueSecure(e *Entry, lines []string, trusted bool, redactionMark string, prefix *jsonFieldPrefix) error {
	if !w.admit() {
		return ErrWriterClosed
	}
	defer w.inFlight.Done()

	rawBuf := w.getJSONBuffer()
	buf := newJSONBuf(rawBuf)

	w.formatJSONContinueSecure(buf, e, lines, trusted, redactionMark, prefix)
	buf.writeByte('\n')

	if w.async != nil {
		buf.commit(rawBuf)
		w.enqueueAsync(rawBuf, e.Level == LevelFatal)
		return nil
	}
	w.mu.Lock()
	err := w.writeOutput(buf.b, 1)
	w.mu.Unlock()
	w.releaseJSONBuf(buf, rawBuf)
	if err != nil {
		return fmt.Errorf("json write failed: %w", err)
	}
	return nil
}

func (w *JSONWriter) formatJSONContinueSecure(buf *jsonBuf, e *Entry, lines []string, trusted bool, redactionMark string, prefix *jsonFieldPrefix) {
	w.writeJSONHeader(buf, e)

	buf.writeString(`,"message":`)
	msg := applySecureTags(e.Message, e.maybeSecure, trusted, redactionMark)
	w.writeJSONString(buf, msg)

	w.writeJSONCaller(buf, e)

	// Continuation lines as a JSON array. OSC 8 sequences are stripped because
	// log aggregators cannot render terminal control sequences.
	buf.writeByte(',')
	w.writeJSONString(buf, continuationKey)
	buf.writeByte(':')
	buf.writeByte('[')
	for i, line := range lines {
		if i > 0 {
			buf.writeByte(',')
		}
		// Line text gets the same secure-tag policy as the header message;
		// OSC 8 stripping is preserved on the post-policy text.
		w.writeJSONString(buf, stripOSC8(applySecureTags(line, e.maybeSecure, trusted, redactionMark)))
	}
	buf.writeByte(']')

	w.writeJSONFields(buf, e.Fields, prefix, FieldTypeContinuationLines, trusted, redactionMark)

	buf.writeByte('}')
}

// Flush drains any buffered output without closing the writer.
// Only has effect when the underlying io.Writer implements Flush.
func (w *JSONWriter) Flush() error {
	if a := w.async; a != nil {
		// Drain through the queue rather than flushing underneath it: the
		// barrier acknowledges only after the drainer wrote everything ahead
		// of it, so the underlying flush sees every accepted record. The
		// inFlight registration keeps Close from retiring the drainer while
		// this barrier is still in flight; a closed writer was already
		// drained and flushed by Close itself.
		if !w.admit() {
			// Close has stopped admission but can still be draining records that
			// were accepted before it. Preserve Flush's barrier contract by
			// waiting for that drain rather than returning while those records
			// remain in flight.
			<-w.closeDone
			return nil
		}
		b := make(chan struct{})
		a.ch <- jsonAsyncItem{barrier: b}
		<-b

		// Serialise the underlying flush with the drainer's writes via the
		// async I/O mutex; w.mu is admission-only here, so a concurrent
		// caller never waits behind this flush either. The in-flight slot
		// spans the flush too: released only after the mutex section, so
		// Close's inFlight.Wait covers the whole operation, not just the
		// barrier. The ordering of Done versus a concurrent Close's final
		// writeMu acquisition has no deterministic test: whether this Flush
		// or Close wins the lock decides only which flush runs last, and
		// both orders are correct, so only the race detector's overlap
		// check (TestAsyncOutput_CloseFlushExclusiveWithConcurrentFlush)
		// observes it.
		a.writeMu.Lock()
		// Defer registration order is deliberate: LIFO runs Unlock first,
		// then Done, so the in-flight slot is released only after the mutex
		// section has fully unwound and Close's inFlight.Wait covers the
		// whole flush.
		defer w.inFlight.Done()
		defer a.writeMu.Unlock()
	} else {
		w.mu.Lock()
		defer w.mu.Unlock()
	}

	if f, ok := w.out.(interface{ Flush() error }); ok {
		return f.Flush()
	}
	return nil
}

func (w *JSONWriter) Close() error {
	w.closeOnce.Do(func() {
		// Created here (not at construction) so zero-value writers are safe;
		// Once's completion guarantee makes the field visible to every caller
		// before the receive below.
		w.closeDone = make(chan struct{})
		defer close(w.closeDone)

		w.mu.Lock()
		w.closed = true
		w.mu.Unlock()

		// Drain admitted callers outside the mutex — they need it for their
		// final writes. When Wait returns no in-flight cycle remains, so the
		// flush below is the last underlying write.
		w.inFlight.Wait()

		flushSink := func() {
			if f, ok := w.out.(interface{ Flush() error }); ok {
				if err := f.Flush(); err != nil && w.closeErr == nil {
					w.closeErr = err
				}
			}
		}

		if a := w.async; a != nil {
			// Admission is gone and every admitted caller has finished its
			// enqueue, so nothing else can enter the queue. The stop sentinel
			// rides behind the last buffered record; its ack means the queue
			// is empty, and done proves the drainer's final write finished
			// before the flush below. There is deliberately no timeout: a
			// stalled sink blocks Close, same as the synchronous contract.
			b := make(chan struct{})
			a.ch <- jsonAsyncItem{barrier: b, stop: true}
			<-b
			<-a.done

			if a.writeErr != nil && w.closeErr == nil {
				w.closeErr = a.writeErr
			}

			// Hold the drainer's I/O mutex across the final flush. An async
			// Flush that admitted before close releases its in-flight slot
			// only after its own writeMu section, so inFlight.Wait covers it;
			// the mutex additionally excludes a Flush that admitted but has
			// not yet reached its section, keeping the sink flush exclusive.
			a.writeMu.Lock()
			flushSink()
			a.writeMu.Unlock()
		} else {
			flushSink()
		}
	})
	// A second concurrent Close waits for the same completed drain and
	// returns the same recorded result — never an early nil.
	<-w.closeDone
	return w.closeErr
}
