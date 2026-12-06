package velocity

import (
	"bytes"
	"sync"
)

// templateBufferPool manages bytes.Buffer instances for template operations.
var templateBufferPool = sync.Pool{
	New: func() any {
		return bytes.NewBuffer(make([]byte, 0, 512))
	},
}

func GetTemplateBuffer() *bytes.Buffer {
	buf, ok := templateBufferPool.Get().(*bytes.Buffer)
	if !ok || buf == nil {
		// Fallback in case pool returns unexpected type
		buf = bytes.NewBuffer(make([]byte, 0, 512))
	}
	buf.Reset()
	return buf
}

func PutTemplateBuffer(buf *bytes.Buffer) {
	if buf == nil {
		return
	}
	// Don't pool buffers that grew too large
	if buf.Cap() > 4096 {
		return
	}
	templateBufferPool.Put(buf)
}

// fieldPool manages pre-allocated field slices.
// Typical logs have 8 or fewer fields, so we pre-allocate this capacity.
type fieldPool struct {
	pool sync.Pool
}

var fieldSlicePool = &fieldPool{
	pool: sync.Pool{
		New: func() any {
			slice := make([]Field, 0, 8)
			return &slice
		},
	},
}

func GetFieldSlice() []Field {
	slicePtr, ok := fieldSlicePool.pool.Get().(*[]Field)
	if !ok || slicePtr == nil {
		// Fallback in case pool returns unexpected type
		slice := make([]Field, 0, 8)
		return slice
	}
	return handOffFieldSlice(slicePtr)
}

// handOffFieldSlice hands the array held by wrapper p to a caller and recycles
// the wrapper through slicePtrPool so PutFieldSlice can reuse it without a
// per-call allocation. The wrapper must not keep pointing at the array just
// handed out: a caller that abandons the slice (a record with more than 64
// fields is never pooled back) would otherwise leave the array, and whatever
// its fields reference, reachable through the pooled wrapper for an extra GC
// cycle.
func handOffFieldSlice(p *[]Field) []Field {
	result := (*p)[:0]
	*p = nil
	slicePtrPool.Put(p)
	return result
}

// GetFieldSliceWithCapacity returns a pooled field slice with at least the
// requested capacity. It exists for API compatibility and external callers:
// the library itself only uses GetFieldSlice (entries rarely need more than the
// pooled default), so this helper has no production callers inside velocity.
// Behaviour is identical to GetFieldSlice except the capacity guarantee.
func GetFieldSliceWithCapacity(capacity int) []Field {
	slicePtr, ok := fieldSlicePool.pool.Get().(*[]Field)
	if !ok || slicePtr == nil {
		// Fallback in case pool returns unexpected type
		return make([]Field, 0, capacity)
	}
	return handOffFieldSliceWithCapacity(slicePtr, capacity)
}

// handOffFieldSliceWithCapacity is handOffFieldSlice for a caller that needs at
// least capacity: a wrapper whose array is too small is detached and its array
// left for the collector, and a fresh array is returned instead.
func handOffFieldSliceWithCapacity(p *[]Field, capacity int) []Field {
	var result []Field
	if cap(*p) < capacity {
		result = make([]Field, 0, capacity)
	} else {
		result = (*p)[:0]
	}
	*p = nil
	slicePtrPool.Put(p)
	return result
}

// slicePtrPool is a secondary pool for the *[]Field wrapper objects themselves.
// Putting &fields (address of a local parameter) into fieldSlicePool.pool causes
// a heap allocation per call because the local copy escapes. Instead, we recycle
// the wrapper pointer from this pool so PutFieldSlice doesn't allocate.
var slicePtrPool = sync.Pool{
	New: func() any {
		s := make([]Field, 0, 8)
		return &s
	},
}

// PutFieldSlice returns a field slice to the pool for reuse.
// The whole backing array is cleared through cap(fields) before pooling:
// Field carries unsafe.Pointer values, so any populated slot — including
// stale storage between len and cap left by earlier re-slicing — would
// otherwise keep the pointed-at values alive (and readable by the next
// borrower) until the array is overwritten. Matches putFieldSnapshot's
// clearing semantics with the same 64-element cap.
func PutFieldSlice(fields []Field) {
	if cap(fields) == 0 {
		return
	}

	// Don't pool slices that grew too large
	if cap(fields) > 64 {
		return
	}

	// Clear through the full capacity: len(fields) may under-report what was
	// populated earlier in this array's life.
	clear(fields[:cap(fields)])

	// Borrow a *[]Field wrapper from slicePtrPool, store the slice into it, and
	// put the wrapper into fieldSlicePool. This avoids the per-call heap allocation
	// that &fields (address of a local parameter copy) would cause.
	p, _ := slicePtrPool.Get().(*[]Field)
	if p == nil {
		s := make([]Field, 0, cap(fields))
		p = &s
	}
	*p = fields[:0]
	fieldSlicePool.pool.Put(p)
}
