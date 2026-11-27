//go:build !race

package velocity

import "testing"

// GetFieldSlice recycles the *[]Field wrapper through slicePtrPool. The wrapper
// must not still point at the array just handed out: a caller that abandons the
// slice (a record with more than 64 fields is never pooled back) would
// otherwise leave the array, and whatever its fields reference, reachable
// through the pooled wrapper for an extra GC cycle. The wrapper is inspected
// directly, straight after the hand-off. Not parallel, and excluded under
// -race, which randomises pool behaviour.
func TestPooledFieldSliceWrapperDoesNotPinHandedOutArray(t *testing.T) {
	check := func(t *testing.T, name string, get func() []Field) {
		t.Helper()
		for range 100 {
			result := get()
			if cap(result) == 0 {
				t.Fatalf("%s returned zero capacity", name)
			}
			wrapper, ok := slicePtrPool.Get().(*[]Field)
			if !ok || wrapper == nil {
				continue
			}
			if cap(*wrapper) > 0 && &(*wrapper)[:1][0] == &result[:1][0] {
				t.Fatalf("%s left the pooled wrapper pointing at the array it handed out", name)
			}
			slicePtrPool.Put(wrapper)
		}
	}
	t.Run("GetFieldSlice", func(t *testing.T) {
		check(t, "GetFieldSlice", GetFieldSlice)
	})
	t.Run("GetFieldSliceWithCapacity reused array", func(t *testing.T) {
		check(t, "GetFieldSliceWithCapacity(4)", func() []Field { return GetFieldSliceWithCapacity(4) })
	})
	t.Run("GetFieldSliceWithCapacity fresh array", func(t *testing.T) {
		check(t, "GetFieldSliceWithCapacity(100)", func() []Field { return GetFieldSliceWithCapacity(100) })
	})
}
