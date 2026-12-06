package velocity

import (
	"bytes"
	"errors"
	"testing"
)

// partialSink accepts the first limit bytes of a write, then fails, the way a
// pipe or socket can after a short write.
type partialSink struct {
	got   bytes.Buffer
	limit int
}

func (s *partialSink) Write(p []byte) (int, error) {
	n := min(s.limit, len(p))
	s.got.Write(p[:n])
	if n < len(p) {
		return n, errors.New("short write")
	}
	return n, nil
}

// delivered plus lost must equal accepted: whole records the sink took are not
// lost, and one it took only partway is.
func TestJSONWriter_PartialWriteLostAccounting(t *testing.T) {
	t.Parallel()

	rec := []byte(`{"message":"one"}` + "\n")
	batch := bytes.Repeat(rec, 5)
	tests := []struct {
		name          string
		limit         int
		wantDelivered int
	}{
		{"nothing accepted", 0, 0},
		{"partway through the first record", len(rec) - 3, 0},
		{"exactly two records", 2 * len(rec), 2},
		{"two records and a fragment", 2*len(rec) + 4, 2},
		{"all but one byte", len(batch) - 1, 4},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			sink := &partialSink{limit: tc.limit}
			w := NewJSONWriter(sink)
			if err := w.writeOutput(batch, 5); err == nil {
				t.Fatal("expected the short write to fail")
			}
			delivered := bytes.Count(sink.got.Bytes(), newlineByte)
			if delivered != tc.wantDelivered {
				t.Fatalf("delivered %d whole records, want %d", delivered, tc.wantDelivered)
			}
			if lost := int(w.LostRecordCount()); lost+delivered != 5 { // #nosec G115 -- small test count
				t.Fatalf("delivered %d + lost %d != 5 accepted", delivered, lost)
			}
			if got := w.WriteErrorCount(); got != 1 {
				t.Fatalf("write errors = %d, want 1 per failed write", got)
			}
		})
	}
}

// The offsets writeBatch relies on come from drain itself: records are queued
// through Write, drained, and the partial write is judged against what drain
// reported. Ring records are opaque bytes, so one may contain several newlines
// and the last may have no terminator; only drain's own bookkeeping can map a
// short write back to whole records.
func TestRingBuffer_PartialWriteDroppedAccounting(t *testing.T) {
	t.Parallel()

	records := [][]byte{
		[]byte("alpha\n"),
		[]byte("multi\nline\n"), // one record, two newlines
		[]byte("unterminated"),  // no trailing newline
		[]byte("delta\n"),
	}
	// Expected record boundaries, computed here and independently of drain.
	bounds := make([]int, 0, len(records))
	total := 0
	for _, r := range records {
		total += len(r)
		bounds = append(bounds, total)
	}
	tests := []struct {
		name          string
		limit         int
		wantDelivered int
	}{
		{"nothing accepted", 0, 0},
		{"inside the first record", 3, 0},
		{"exactly the first record", bounds[0], 1},
		{"after the first newline of the second record", bounds[0] + len("multi\n"), 1},
		{"exactly the first two", bounds[1], 2},
		{"inside the unterminated record", bounds[1] + 4, 2},
		{"exactly three", bounds[2], 3},
		{"all but one byte", total - 1, 3},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			sink := &partialSink{limit: tc.limit}
			rb := &RingBuffer{
				entries:   make([]RingBufferEntry, 8),
				mask:      7,
				batchSize: 8,
				writer:    sink,
			}
			for _, r := range records {
				if !rb.Write(r) {
					t.Fatal("ring rejected a record")
				}
			}
			ends := make([]int, 0, len(records))
			buf, n := rb.drain(nil, &ends)
			if n != len(records) || len(ends) != len(records) {
				t.Fatalf("drain returned %d records and %d offsets, want %d", n, len(ends), len(records))
			}
			rb.writeBatch(buf, ends)
			if dropped := int(rb.DroppedCount()); dropped+tc.wantDelivered != len(records) { // #nosec G115 -- small test count
				t.Fatalf("delivered %d + dropped %d != %d accepted", tc.wantDelivered, dropped, len(records))
			}
			if got := rb.writeErrors.Load(); got != 1 {
				t.Fatalf("write errors = %d, want 1", got)
			}
		})
	}
}
