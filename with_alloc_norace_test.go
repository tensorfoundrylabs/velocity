//go:build !race

package velocity

import "testing"

// Guards against encoding the JSON prefix inside With. A child that never
// reaches the JSON writer must pay only for the Logger and its base-field
// slice; the prefix is built on first write. Excluded under -race because the
// detector changes allocation counts.
func TestWith_DoesNotEncodeJSONPrefixEagerly(t *testing.T) {
	l := New(WithProduction(), WithStructuredOutput(ioDiscardSink{}))
	if l.jsonWriter == nil {
		t.Fatal("test needs a JSON writer attached")
	}
	f1, f2 := String("service", "api"), String("region", "ap-southeast-2")
	allocs := testing.AllocsPerRun(200, func() { benchChild = l.With(f1, f2) })
	// Logger + base-field slice. Eager encoding adds the prefix string.
	if allocs != 2 {
		t.Fatalf("With allocates %v times, want 2 (eager prefix encoding adds a third)", allocs)
	}
	if child := l.With(f1, f2); child.jsonPrefix.built.Load() != nil {
		t.Fatal("With built the JSON prefix before any structured write")
	}
}
