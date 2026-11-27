package velocity

import (
	"errors"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// defaultBatch enables batching with every bound at its default.
var defaultBatch = AsyncBatchConfig{MaxRecords: DefaultAsyncBatchRecords}

func TestAsyncBatching_BoundsAndFIFO(t *testing.T) {
	sink := newGatedSink()
	logger := newBatchedTestLogger(t, sink, AsyncConfig{Queue: 16}, AsyncBatchConfig{MaxRecords: 2, MaxBytes: 256})
	logger.Info("first")
	<-sink.entered

	msgs := []string{"first", "one", "two", "three", strings.Repeat("m", 150), strings.Repeat("x", 1024), "four", "five"}
	for _, msg := range msgs[1:] {
		logger.Info(msg)
	}
	close(sink.release)
	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}
	writes := sink.snapshot()
	wantRecords := []int{1, 2, 1, 1, 1, 2}
	if len(writes) != len(wantRecords) {
		t.Fatalf("sink received %d writes, want %d", len(writes), len(wantRecords))
	}
	var lines []string
	for i, write := range writes {
		records := strings.Split(write, "\n")
		if len(records) != wantRecords[i] {
			t.Errorf("write %d contains %d records, want %d", i, len(records), wantRecords[i])
		}
		if len(records) > 1 && len(write)+1 > 256 {
			t.Errorf("write %d contains %d bytes, want at most 256", i, len(write)+1)
		}
		lines = append(lines, records...)
	}
	checkBatchMessages(t, lines, msgs)
}

func TestAsyncBatching_FlushAndFatalBarriers(t *testing.T) {
	for _, operation := range []string{"Flush", "Fatal"} {
		t.Run(operation, func(t *testing.T) {
			sink := newGatedSink()
			handlerWrites := make(chan []string, 1)
			logger := newBatchedTestLogger(t, sink, AsyncConfig{Queue: 4, OnFull: AsyncDrop}, defaultBatch,
				WithFatalHandler(func() { handlerWrites <- sink.snapshot() }))
			logger.Info("first")
			<-sink.entered
			logger.Info("queued-one")
			logger.Info("queued-two")

			done := make(chan error, 1)
			go func() {
				if operation == "Fatal" {
					logger.Fatal("fatal")
					done <- nil
				} else {
					done <- logger.jsonWriter.Flush()
				}
			}()
			waitFor(t, func() bool { return len(logger.jsonWriter.async.ch) == 3 }, time.Second, time.Millisecond, "batch barrier queued")
			close(sink.release)
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(time.Second):
				t.Fatalf("%s did not return after sink was released", operation)
			}

			writes := sink.snapshot()
			want := []string{"first", "queued-one", "queued-two"}
			if operation == "Fatal" {
				writes = <-handlerWrites
				want = append(want, "fatal")
			}
			checkBatchMessages(t, strings.Split(strings.Join(writes, "\n"), "\n"), want)
		})
	}
}

func TestAsyncBatching_BatchFailureAndQueueDrops(t *testing.T) {
	failure := errors.New("structured write failed")
	sink := newGatedSink()
	sink.failFrom = 2
	sink.failWith = func(int) error { return failure }
	logger := newBatchedTestLogger(t, sink, AsyncConfig{Queue: 3, OnFull: AsyncDrop}, defaultBatch)
	logger.Info("first")
	<-sink.entered
	for range 5 {
		logger.Info("burst")
	}
	if got := logger.WriteErrorCounts().Structured; got != 0 {
		t.Errorf("structured write errors with full queue = %d, want 0", got)
	}
	close(sink.release)
	if err := logger.Close(); !errors.Is(err, failure) {
		t.Errorf("Close = %v, want %v", err, failure)
	}
	if got := logger.WriteErrorCounts().Structured; got != 1 {
		t.Errorf("structured write errors after Close = %d, want 1 for the failed batch", got)
	}
	if got := logger.WriteErrorCounts().StructuredLost; got != 3 {
		t.Errorf("structured lost records = %d, want the 3 queued records in the failed batch", got)
	}
	if got := logger.StructuredDroppedCount(); got != 2 {
		t.Errorf("queue drops = %d, want 2", got)
	}
}

func newBatchedTestLogger(t *testing.T, sink *gatedSink, cfg AsyncConfig, batch AsyncBatchConfig, opts ...Option) *Logger {
	t.Helper()
	cfg.Batch = batch
	logger := New(append([]Option{WithProduction(), WithStructuredOutput(sink), WithAsyncOutput(cfg)}, opts...)...)
	t.Cleanup(func() {
		// Unblock the drainer if an assertion failed before the test released it.
		select {
		case <-sink.release:
		default:
			close(sink.release)
		}
		_ = logger.Close()
	})
	return logger
}

func checkBatchMessages(t *testing.T, lines, want []string) {
	t.Helper()
	got := make([]string, 0, len(lines))
	for _, line := range parseWholeJSONLines(t, lines) {
		got = append(got, line.Message)
	}
	if !slices.Equal(got, want) {
		t.Errorf("JSON messages = %q, want %q", got, want)
	}
}

func TestAsyncBatching_PerWriterTrust(t *testing.T) {
	trusted, untrusted := newGatedSink(), newGatedSink()
	release := sync.OnceFunc(func() {
		close(trusted.release)
		close(untrusted.release)
	})
	logger := New(WithProduction(), WithStructuredOutput(nil))
	t.Cleanup(func() {
		release()
		_ = logger.Close()
	})
	trustedWriter := NewAsyncJSONWriter(trusted, AsyncConfig{Queue: 16, Batch: defaultBatch})
	untrustedWriter := NewAsyncJSONWriter(untrusted, AsyncConfig{Queue: 16, Batch: defaultBatch})
	logger.AddWriter("trusted", trustedWriter, WriterTrusted())
	logger.AddWriter("untrusted", untrustedWriter, WriterRedactionMark("MASK"))
	logger.Info("first")
	<-trusted.entered
	<-untrusted.entered
	for range 3 {
		logger.Info("<secure>private message</secure>", Secure("token", "private field"))
	}
	waitFor(t, func() bool {
		return len(trustedWriter.async.ch) == 3 && len(untrustedWriter.async.ch) == 3
	}, time.Second, time.Millisecond, "both named writers queued three records")
	release()
	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		sink *gatedSink
		msg  string
		part string
	}{
		{trusted, "private message", `"token":"private field"`},
		{untrusted, "MASK", `"token":"[REDACTED]"`},
	} {
		writes := tc.sink.snapshot()
		if len(writes) != 2 {
			t.Fatalf("%s sink has %d writes, want 2", tc.msg, len(writes))
		}
		checkBatchMessages(t, strings.Split(writes[1], "\n"), []string{tc.msg, tc.msg, tc.msg})
		if count := strings.Count(writes[1], tc.part); count != 3 {
			t.Errorf("batch contains %d instances of %q, want 3", count, tc.part)
		}
	}
}

// A failed batch is one write error but many lost records; the loss must be
// observable and distinct from queue drops.
func TestAsyncBatching_FailedBatchCountsLostRecords(t *testing.T) {
	failure := errors.New("sink failed")
	sink := newGatedSink()
	sink.failFrom = 2
	sink.failWith = func(int) error { return failure }
	logger := newBatchedTestLogger(t, sink, AsyncConfig{Queue: 128}, AsyncBatchConfig{MaxRecords: 64})
	logger.Info("first")
	<-sink.entered
	for range 64 {
		logger.Info("queued")
	}
	close(sink.release)
	if err := logger.Close(); !errors.Is(err, failure) {
		t.Fatalf("Close = %v, want %v", err, failure)
	}
	counts := logger.WriteErrorCounts()
	if counts.Structured != 1 || counts.StructuredLost != 64 {
		t.Errorf("errors=%d lost=%d, want 1 failed write losing 64 records", counts.Structured, counts.StructuredLost)
	}
	if got := logger.StructuredDroppedCount(); got != 0 {
		t.Errorf("queue drops = %d, want 0: losses belong to the write path", got)
	}
}

func TestJSONWriter_SyncFailureLosesOneRecordPerError(t *testing.T) {
	failure := errors.New("sink failed")
	logger := New(WithProduction(), WithStructuredOutput(writeErrorTestSink{err: failure}))
	for range 3 {
		logger.Info("record")
	}
	counts := logger.WriteErrorCounts()
	if counts.Structured != 3 || counts.StructuredLost != 3 {
		t.Errorf("errors=%d lost=%d, want 3 and 3", counts.Structured, counts.StructuredLost)
	}
	_ = logger.Close()
}

func TestAsyncBatchConfig_Validation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		batch   AsyncBatchConfig
		wantErr bool
	}{
		{"zero disables batching", AsyncBatchConfig{}, false},
		{"defaults", AsyncBatchConfig{MaxRecords: DefaultAsyncBatchRecords}, false},
		{"upper bounds", AsyncBatchConfig{MaxRecords: MaxAsyncBatchRecords, MaxBytes: MaxAsyncBatchBytes}, false},
		{"MaxBytes max int", AsyncBatchConfig{MaxBytes: math.MaxInt}, true},
		{"MaxBytes over cap", AsyncBatchConfig{MaxBytes: MaxAsyncBatchBytes + 1}, true},
		{"MaxRecords over cap", AsyncBatchConfig{MaxRecords: MaxAsyncBatchRecords + 1}, true},
		{"negative MaxBytes", AsyncBatchConfig{MaxBytes: -1}, true},
		{"negative MaxRecords", AsyncBatchConfig{MaxRecords: -5}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			logger, err := TryNew(WithProduction(), WithStructuredOutput(ioDiscardSink{}),
				WithAsyncOutput(AsyncConfig{Batch: tc.batch}))
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidAsyncBatch) {
					t.Fatalf("TryNew error = %v, want ErrInvalidAsyncBatch", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("TryNew = %v", err)
			}
			_ = logger.Close()
		})
	}
}

// NewAsyncJSONWriter cannot return an error, so absurd bounds are clamped; the
// drainer must still start and deliver rather than panic on makeslice.
func TestNewAsyncJSONWriter_ClampsBatchBounds(t *testing.T) {
	t.Parallel()

	sink := newGatedSink()
	close(sink.release)
	w := NewAsyncJSONWriter(sink, AsyncConfig{Queue: 8, Batch: AsyncBatchConfig{MaxBytes: math.MaxInt, MaxRecords: -3}})
	for range 4 {
		e := GetEntry()
		e.SetMessage("clamped")
		if err := w.Write(e); err != nil {
			t.Fatal(err)
		}
		e.Release()
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if got := len(sink.snapshot()); got == 0 {
		t.Fatal("no records delivered")
	}
}

func TestAsyncBatchConfig_Resolve(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      AsyncBatchConfig
		want    AsyncBatchConfig
		enabled bool
	}{
		{"zero is off", AsyncBatchConfig{}, AsyncBatchConfig{}, false},
		{"MaxRecords one is off", AsyncBatchConfig{MaxRecords: 1, MaxBytes: 4096}, AsyncBatchConfig{}, false},
		{"all negative is off", AsyncBatchConfig{MaxRecords: -1, MaxBytes: -1}, AsyncBatchConfig{}, false},
		{
			"MaxBytes alone uses the record default",
			AsyncBatchConfig{MaxBytes: 2048},
			AsyncBatchConfig{MaxRecords: DefaultAsyncBatchRecords, MaxBytes: 2048},
			true,
		},
		{
			"MaxRecords alone uses the byte default",
			AsyncBatchConfig{MaxRecords: 8},
			AsyncBatchConfig{MaxRecords: 8, MaxBytes: DefaultAsyncBatchBytes},
			true,
		},
		{
			"over cap is clamped",
			AsyncBatchConfig{MaxRecords: math.MaxInt, MaxBytes: math.MaxInt},
			AsyncBatchConfig{MaxRecords: MaxAsyncBatchRecords, MaxBytes: MaxAsyncBatchBytes},
			true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, enabled := tc.in.resolve()
			if enabled != tc.enabled || got != tc.want {
				t.Fatalf("resolve(%+v) = %+v, %t; want %+v, %t", tc.in, got, enabled, tc.want, tc.enabled)
			}
		})
	}
}
