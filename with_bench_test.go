package velocity

import (
	"io"
	"testing"
)

// These measure child creation alone. With once encoded the full JSON prefix
// eagerly, which made loggers that never reach the JSON writer pay for it.

var benchChild *Logger

func newWithBenchParent() *Logger {
	return New(WithProduction(), WithStructuredOutput(ioDiscardSink{}))
}

func BenchmarkWithOnly_TwoFields(b *testing.B) {
	l := newWithBenchParent()
	b.ReportAllocs()
	for b.Loop() {
		benchChild = l.With(String("service", "api"), String("region", "ap-southeast-2"))
	}
}

func BenchmarkWithOnly_RequestOnTenFieldParent(b *testing.B) {
	l := newWithBenchParent().With(
		String("k1", "v1"), String("k2", "v2"), String("k3", "v3"),
		String("k4", "v4"), String("k5", "v5"), Int("k6", 6),
		Int("k7", 7), Bool("k8", true), Float64("k9", 9.9), String("k10", "v10"),
	)
	b.ReportAllocs()
	for b.Loop() {
		benchChild = l.WithRequest("req-0123456789abcdef")
	}
}

func BenchmarkWithOnly_Chained(b *testing.B) {
	l := newWithBenchParent()
	b.ReportAllocs()
	for b.Loop() {
		benchChild = l.With(String("service", "api")).With(String("region", "ap-southeast-2")).WithRequest("req-0123456789abcdef")
	}
}

// Control: no JSON writer, so no prefix work on either side of a comparison.
func BenchmarkWithOnly_NoJSONWriterControl(b *testing.B) {
	l := New(WithDevelopment(), WithConsoleOutput(io.Discard))
	b.ReportAllocs()
	for b.Loop() {
		benchChild = l.With(String("service", "api"), String("region", "ap-southeast-2"))
	}
}
