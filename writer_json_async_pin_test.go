package velocity

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// Each path through the async drainers has its own write call, and each must
// report how many records a failed write carried. A failing sink makes the
// outcome deterministic: every write fails, so lost must equal records accepted.

func newFailingAsyncLogger(t *testing.T, batch AsyncBatchConfig) *Logger {
	t.Helper()
	l := New(
		WithProduction(),
		WithStructuredOutput(writeErrorTestSink{err: errors.New("sink failed")}),
		WithAsyncOutput(AsyncConfig{Queue: 16, Batch: batch}),
		WithFatalHandler(func() {}),
	)
	t.Cleanup(func() { _ = l.Close() })
	return l
}

func TestAsyncLostRecords_PerDrainPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		batch AsyncBatchConfig
		log   func(*Logger)
		want  uint64
	}{
		{"unbatched records", AsyncBatchConfig{}, func(l *Logger) {
			for range 3 {
				l.Info("record")
			}
		}, 3},
		{"unbatched fatal", AsyncBatchConfig{}, func(l *Logger) { l.Fatal("fatal") }, 1},
		{"batched lone record", AsyncBatchConfig{MaxRecords: 8}, func(l *Logger) { l.Info("record") }, 1},
		{"batched oversize record", AsyncBatchConfig{MaxRecords: 8, MaxBytes: 64}, func(l *Logger) {
			l.Info(strings.Repeat("x", 200))
		}, 1},
		{"batched fatal", AsyncBatchConfig{MaxRecords: 8}, func(l *Logger) { l.Fatal("fatal") }, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			l := newFailingAsyncLogger(t, tc.batch)
			tc.log(l)
			_ = l.Close()
			counts := l.WriteErrorCounts()
			if counts.StructuredLost != tc.want {
				t.Errorf("lost = %d, want %d", counts.StructuredLost, tc.want)
			}
			if counts.Structured == 0 || counts.Structured > counts.StructuredLost {
				t.Errorf("write errors = %d with %d lost", counts.Structured, counts.StructuredLost)
			}
		})
	}
}

// Fatal and Flush ride barriers the drainer must close. A missing close would
// hang the caller forever, so each runs under a bounded wait that fails the
// test instead.
func TestAsyncBarriers_CompleteWithinBound(t *testing.T) {
	t.Parallel()

	for name, batch := range map[string]AsyncBatchConfig{
		"unbatched": {},
		"batched":   {MaxRecords: 8},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sink := newGatedSink()
			close(sink.release)
			l := New(
				WithProduction(),
				WithStructuredOutput(sink),
				WithAsyncOutput(AsyncConfig{Queue: 16, Batch: batch}),
				WithFatalHandler(func() {}),
			)
			done := make(chan struct{})
			go func() {
				defer close(done)
				l.Info("before")
				l.Fatal("fatal")
				l.Info("after")
				_ = l.Close()
			}()
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Fatal("async barrier never completed")
			}
			if got := len(sink.snapshot()); got != 3 {
				t.Fatalf("sink saw %d records, want 3", got)
			}
		})
	}
}

// A prefix claiming more fields than the entry holds must not slice out of
// range; the entry's own fields are written as given.
func TestWriteJSONFields_PrefixLongerThanFieldsFallsBack(t *testing.T) {
	t.Parallel()

	var out strings.Builder
	w := NewJSONWriter(&out)
	e := GetEntry()
	defer e.Release()
	e.SetMessage("m")
	e.Fields = append(e.Fields, String("k", "v"))
	stale := &jsonFieldPrefix{encoded: `,"stale":1`, fieldCount: 5}
	if err := w.writeSecure(e, false, "[REDACTED]", stale); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"k":"v"`) || strings.Contains(out.String(), "stale") {
		t.Fatalf("unexpected output: %s", out.String())
	}
}
