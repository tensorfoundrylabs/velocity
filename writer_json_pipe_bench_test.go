package velocity

import (
	"bytes"
	"errors"
	"io"
	"os"
	"slices"
	"sync"
	"testing"
	"time"
)

// BenchmarkAsyncJSONPipe measures end-to-end time per attempted record, from
// producer startup through logger Close and receipt of the final pipe bytes.
// The sampled caller latency measures individual Info calls separately.
func BenchmarkAsyncJSONPipe(b *testing.B) {
	b.Run("UnbatchedBlock", func(b *testing.B) {
		benchmarkAsyncJSONPipe(b, AsyncBlock, AsyncBatchConfig{})
	})
	b.Run("UnbatchedDrop", func(b *testing.B) {
		benchmarkAsyncJSONPipe(b, AsyncDrop, AsyncBatchConfig{})
	})
	batch := AsyncBatchConfig{MaxRecords: 32, MaxBytes: 8192}
	b.Run("BatchedBlock", func(b *testing.B) {
		benchmarkAsyncJSONPipe(b, AsyncBlock, batch)
	})
	b.Run("BatchedDrop", func(b *testing.B) {
		benchmarkAsyncJSONPipe(b, AsyncDrop, batch)
	})
}

type benchmarkPipeSink struct {
	file   *os.File
	writes int
}

func (s *benchmarkPipeSink) Write(p []byte) (int, error) {
	s.writes++ // Only the structured drainer writes. The benchmark reads after Close.
	return s.file.Write(p)
}

func benchmarkAsyncJSONPipe(b *testing.B, policy AsyncPolicy, batch AsyncBatchConfig) {
	b.Helper()
	source, destination, err := os.Pipe()
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = source.Close() })
	result := make(chan struct {
		records int
		err     error
	}, 1)
	go func() {
		var records int
		buf := make([]byte, 32*1024)
		for {
			n, readErr := source.Read(buf)
			records += bytes.Count(buf[:n], newlineByte)
			if readErr != nil {
				if errors.Is(readErr, io.EOF) {
					readErr = nil
				}
				result <- struct {
					records int
					err     error
				}{records: records, err: readErr}
				return
			}
		}
	}()

	sink := &benchmarkPipeSink{file: destination}
	logger := New(
		WithProduction(),
		WithStructuredOutput(sink),
		WithAsyncOutput(AsyncConfig{Queue: 256, OnFull: policy, Batch: batch}),
	)
	fields := fiveFields()
	var sampleMu sync.Mutex
	var samples []time.Duration
	b.ReportAllocs()
	b.ResetTimer()
	start := time.Now()
	b.RunParallel(func(pb *testing.PB) {
		var callerSamples []time.Duration
		for i := 0; pb.Next(); i++ {
			// Spread measurements across producers without timing every call.
			if i%256 == 0 {
				start := time.Now()
				logger.Info("request completed", fields...)
				callerSamples = append(callerSamples, time.Since(start))
				continue
			}
			logger.Info("request completed", fields...)
		}
		sampleMu.Lock()
		samples = append(samples, callerSamples...)
		sampleMu.Unlock()
	})
	drainStart := time.Now()
	closeErr := logger.Close()
	drain := time.Since(drainStart)
	sinkCloseErr := destination.Close() // Signal EOF after the logger writes the final record.
	delivered := <-result
	deliveryElapsed := time.Since(start)
	b.StopTimer()
	if err := errors.Join(closeErr, sinkCloseErr, delivered.err); err != nil {
		b.Fatal(err)
	}
	dropped := logger.StructuredDroppedCount()
	if uint64(delivered.records)+dropped != uint64(b.N) { // #nosec G115 -- delivered.records counts newline delimiters.
		b.Fatalf("delivered %d + dropped %d, want %d", delivered.records, dropped, b.N)
	}
	if policy == AsyncBlock && dropped != 0 {
		b.Fatalf("blocking writer dropped %d records", dropped)
	}
	slices.Sort(samples)
	p99 := (99*len(samples)+99)/100 - 1
	b.ReportMetric(float64(samples[p99].Nanoseconds()), "caller-p99-ns")
	b.ReportMetric(float64(delivered.records)/deliveryElapsed.Seconds(), "delivered/s")
	b.ReportMetric(100*float64(dropped)/float64(b.N), "drop-%")
	b.ReportMetric(float64(drain)/float64(time.Millisecond), "drain-ms")
	b.ReportMetric(float64(sink.writes)/float64(delivered.records), "sink-W/record")
}
