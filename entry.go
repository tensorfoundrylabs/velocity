package velocity

import (
	"bytes"
	"sync"
	"sync/atomic"
	"time"
)

// Entry represents a single log entry designed for reuse via sync.Pool.
type Entry struct {
	Time time.Time

	logger *Logger

	// Buffer for formatted output - reused across entries
	buffer *bytes.Buffer

	// barrier is set only on private sentinel entries created by
	// MultiWriter.WriteReliable (never on pooled or user entries). A worker
	// that dequeues a barrier entry closes the channel instead of writing it,
	// acknowledging that everything ahead of it on the same FIFO channel —
	// including the entry the barrier was sent behind — has been processed.
	// See the F1 finding: aggregate counters cannot provide this guarantee.
	barrier chan struct{}

	Message string

	Caller   string
	Function string

	Fields []Field

	Line int

	Level Level

	// written indicates whether entry.Write() was called
	// Must be atomic for safe access across goroutines
	written atomic.Uint32

	// Reference count for pool safety
	// Starts at 1 when acquired, decremented on Release
	// Only returned to pool when count reaches 0
	refCount atomic.Int32

	// forceTreeDisplay indicates that fields should always be displayed in tree format
	forceTreeDisplay bool

	// maybeSecure is set when the message contains '<' and scanSecure is active.
	// Writers check this to decide whether to run the <secure>...</secure> redaction pass.
	// Kept on Entry (not inlined into every Field) because the common case is false.
	maybeSecure bool

	// statusKind carries the StatusKind for Logger.Status calls.
	// statusKindNone (0xFF) means no status was set; this allows StatusOK (0) to be
	// a valid value without ambiguity. One byte — measured to have zero hot-path cost
	// on entries that never call Logger.Status.
	statusKind StatusKind
}

// entryPool manages Entry object reuse to minimise allocations.
// Buffer is intentionally omitted here; Buffer() lazy-allocates on first use
// so entries that never call Buffer() (the majority) pay nothing.
var entryPool = sync.Pool{
	New: func() any {
		return &Entry{
			Fields: GetFieldSlice(),
		}
	},
}

func GetEntry() *Entry {
	e, ok := entryPool.Get().(*Entry)
	if !ok || e == nil {
		// Fallback in case pool returns unexpected type
		e = &Entry{
			Fields: GetFieldSlice(),
		}
	}
	e.prepare()
	return e
}

// prepare readies a pooled entry for its next owner. Release already cleared
// the field array through its capacity and the string and pointer members, so
// this does not repeat that work (it was a second full-capacity clear on every
// log call) and it skips Reset's refCount store of 0 ahead of the store of 1.
// A non-empty Fields means something appended after release, or the entry never
// came through Release: that span is cleared through its capacity here, so no
// stale field can reach the new owner either way.
func (e *Entry) prepare() {
	if len(e.Fields) != 0 {
		clear(e.Fields[:cap(e.Fields)])
		e.Fields = e.Fields[:0]
	}
	e.resetScalars()
	// Clear the buffer's content from the previous use without releasing the allocation.
	if e.buffer != nil {
		e.buffer.Reset()
	}
	e.refCount.Store(1)
}

// Reset prepares the Entry for reuse, clearing all fields but keeping allocated memory.
func (e *Entry) Reset() {
	clear(e.Fields[:cap(e.Fields)])
	e.Fields = e.Fields[:0]
	e.resetScalars()
	e.refCount.Store(0)
}

// resetScalars clears everything except Fields, the buffer and the ref count.
// Don't reset e.buffer: nil stays nil, an allocated buffer keeps its capacity
// and is Reset on next use.
func (e *Entry) resetScalars() {
	e.Level = LevelInfo
	e.Time = time.Time{}
	e.Message = ""
	e.logger = nil
	e.Caller = ""
	e.Function = ""
	e.Line = 0
	// A load first: the store is a locked exchange on amd64 and written is
	// almost always already zero.
	if e.written.Load() != 0 {
		e.written.Store(0)
	}
	e.forceTreeDisplay = false
	e.maybeSecure = false
	e.barrier = nil
	e.statusKind = statusKindNone
}

// Retain increments the reference count.
// Call this before passing the entry to async handlers.
func (e *Entry) Retain() {
	e.refCount.Add(1)
}

// Release decrements the reference count and returns to pool when zero.
// Exactly one goroutine performs cleanup and pool return, whatever the races.
func (e *Entry) Release() {
	// Sole owner (the common case): decrement and claim cleanup in one CAS.
	if e.refCount.CompareAndSwap(1, -1) {
		e.recycle()
		return
	}
	e.releaseShared()
}

// releaseShared handles an entry with several holders, and a double release.
func (e *Entry) releaseShared() {
	newCount := e.refCount.Add(-1)

	// If ref count > 0, other goroutines still hold references
	if newCount > 0 {
		return
	}

	// If ref count < 0, something is wrong (double-release)
	// Reset to 0 to prevent further negative counts
	if newCount < 0 {
		e.refCount.Store(0)
		return
	}

	// refCount == 0: we're the last holder, try to return to pool
	// Use CAS to ensure only ONE goroutine does this even with races
	for {
		if e.refCount.Load() != 0 {
			// Another goroutine already handled cleanup
			return
		}
		// Try to swap from 0 to -1 (indicating cleanup in progress)
		if e.refCount.CompareAndSwap(0, -1) {
			break
		}
	}
	e.recycle()
}

// recycle runs once, by the goroutine that won the claim, and pools the entry.
func (e *Entry) recycle() {
	e.clearForPool()
	entryPool.Put(e)
}

// clearForPool drops the references a pooled entry would otherwise keep alive:
// its strings, logger, field values and the time's *time.Location (a custom
// location, and whatever it pins, would otherwise outlive the record until the
// entry was reused). No asynchronous owner remains, so clear before pooling.
// An oversized or missing field slice is replaced with fresh pooled storage
// (GetEntry callers expect capacity, and the slog bridge's context sink
// appends straight onto Fields); otherwise the whole backing array is cleared
// through its capacity so no field keeps a pointer alive. What stays is the
// reusable buffer (its bytes persist until the next Buffer user, and an
// oversized one is dropped) and barrier, which is only ever set on private
// sentinels that WriteReliable's workers acknowledge and never release.
func (e *Entry) clearForPool() {
	if cap(e.Fields) > 64 || cap(e.Fields) == 0 {
		e.Fields = GetFieldSlice()
	} else {
		clear(e.Fields[:cap(e.Fields)])
		e.Fields = e.Fields[:0]
	}
	e.Message, e.Caller, e.Function, e.logger = "", "", "", nil
	e.Time = time.Time{}
	if e.buffer != nil && e.buffer.Cap() > 65536 {
		e.buffer = nil
	}
}

func (e *Entry) WithField(key string, value any) *Entry {
	e.Fields = append(e.Fields, Any(key, value))
	return e
}

func (e *Entry) WithFields(fields ...Field) *Entry {
	e.Fields = append(e.Fields, fields...)
	return e
}

func (e *Entry) WithError(err error) *Entry {
	if err != nil {
		e.Fields = append(e.Fields, Error("error", err))
	}
	return e
}

func (e *Entry) SetTime(t time.Time) *Entry {
	e.Time = t
	return e
}

func (e *Entry) SetLevel(level Level) *Entry {
	e.Level = level
	return e
}

func (e *Entry) SetMessage(msg string) *Entry {
	e.Message = msg
	return e
}

// Buffer returns the entry's buffer for direct writing to avoid allocations.
func (e *Entry) Buffer() *bytes.Buffer {
	if e.buffer == nil {
		e.buffer = bytes.NewBuffer(make([]byte, 0, 256))
	}
	return e.buffer
}

// Bytes returns the formatted entry as bytes.
// The returned slice is only valid until Release() is called.
func (e *Entry) Bytes() []byte {
	if e.buffer == nil {
		return nil
	}
	return e.buffer.Bytes()
}

// String returns the formatted entry as a string.
// Allocates - avoid in hot paths.
func (e *Entry) String() string {
	if e.buffer == nil {
		return ""
	}
	return e.buffer.String()
}

func (e *Entry) Write() {
	e.written.Store(1)
}
