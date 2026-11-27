package velocity

import "testing"

// The *[]Field wrapper the getters recycle through slicePtrPool must not keep
// pointing at the array just handed out: a caller that abandons the slice (a
// record with more than 64 fields is never pooled back) would otherwise leave
// the array, and whatever its fields reference, reachable through the pooled
// wrapper for an extra GC cycle. The hand-off helpers take the wrapper as an
// argument, so each case uses a known wrapper and array instead of whatever
// sync.Pool happens to return, and asserts on that wrapper immediately.
func TestFieldSliceHandOffDetachesWrapper(t *testing.T) {
	t.Parallel()

	t.Run("handOffFieldSlice", func(t *testing.T) {
		t.Parallel()
		arr := make([]Field, 0, 8)
		wrapped := arr // the wrapper's own slice header; the hand-off nils it
		w := &wrapped
		result := handOffFieldSlice(w)
		if *w != nil {
			t.Fatal("wrapper still points at the array it handed out")
		}
		if cap(result) != 8 || &result[:1][0] != &arr[:1][0] {
			t.Fatal("hand-off should return the wrapper's own array")
		}
	})
	t.Run("handOffFieldSliceWithCapacity reuses a large enough array", func(t *testing.T) {
		t.Parallel()
		arr := make([]Field, 0, 16)
		wrapped := arr
		w := &wrapped
		result := handOffFieldSliceWithCapacity(w, 4)
		if *w != nil {
			t.Fatal("wrapper still points at the array it handed out")
		}
		if &result[:1][0] != &arr[:1][0] {
			t.Fatal("a large enough array should be reused")
		}
	})
	t.Run("handOffFieldSliceWithCapacity replaces a too-small array", func(t *testing.T) {
		t.Parallel()
		arr := make([]Field, 0, 8)
		wrapped := arr // the wrapper's own slice header; the hand-off nils it
		w := &wrapped
		result := handOffFieldSliceWithCapacity(w, 100)
		if *w != nil {
			t.Fatal("wrapper still points at the array it left behind")
		}
		if cap(result) < 100 || &result[:1][0] == &arr[:1][0] {
			t.Fatal("a too-small array must be replaced by a fresh one")
		}
	})
}
