package velocity

import (
	"errors"
	"maps"
	"testing"
)

type writeErrorTestSink struct{ err error }

func (s writeErrorTestSink) Write([]byte) (int, error) { return 0, s.err }

func TestLogger_WriteErrorCounts(t *testing.T) {
	failure := errors.New("sink failed")
	sink := writeErrorTestSink{err: failure}
	logger := New(WithProduction(), WithConsoleOutput(sink), WithStructuredOutput(sink), WithLevels(LevelInfo))
	child := logger.With(String("source", "child"))
	logger.AddWriter("custom", WriterFunc(func(*Entry) error { return failure }))
	logger.AddWriter("sync-json", NewJSONWriter(sink))
	logger.AddWriter("async-json", NewFilteredWriter(NewBatchedAsyncJSONWriter(sink, AsyncConfig{}, AsyncBatchConfig{}), func(*Entry) bool { return true }))
	logger.AddWriter("healthy", &NoOpWriter{})
	child.Info("request complete")
	child.Newline()
	child.BannerLines("banner")

	if err := child.Close(); !errors.Is(err, failure) {
		t.Errorf("Close = %v, want recorded async write error %v", err, failure)
	}
	wantNamed := map[string]uint64{"custom": 1, "sync-json": 1, "async-json": 1, "healthy": 0}
	for _, l := range []*Logger{logger, child} {
		counts := l.WriteErrorCounts()
		if counts.Console != 3 || counts.Structured != 1 || !maps.Equal(counts.Named, wantNamed) {
			t.Errorf("WriteErrorCounts = %+v, want console=3 structured=1 named=%v", counts, wantNamed)
		}
		delete(counts.Named, "healthy")
	}
	if got := logger.StructuredDroppedCount(); got != 0 {
		t.Errorf("structured drops = %d after write errors, want 0", got)
	}
}

func TestMultiWriter_WriteErrorCountsFollowRegistration(t *testing.T) {
	mw := NewMultiWriter()
	t.Cleanup(func() { _ = mw.Close() })
	failure := errors.New("first registration failed")
	mw.AddWriter("sink", WriterFunc(func(*Entry) error { return failure }))
	e := GetEntry()
	e.SetMessage("message")
	defer e.Release()
	if err := mw.WriteReliable(e); err != nil {
		t.Fatalf("WriteReliable = %v, want nil", err)
	}
	if got := mw.WriteErrorCounts()["sink"]; got != 1 {
		t.Errorf("first registration write errors = %d, want 1", got)
	}
	mw.AddWriter("sink", &NoOpWriter{})
	if got, exists := mw.WriteErrorCounts()["sink"]; !exists || got != 0 {
		t.Errorf("replacement write errors = %d, exists=%t, want zero and present", got, exists)
	}
	mw.RemoveWriter("sink")
	if _, exists := mw.WriteErrorCounts()["sink"]; exists {
		t.Error("removed registration remains in snapshot")
	}
}
