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

// Create a child, write once (or twice), discard it: the per-request pattern
// behind FromContext and WithRequest. A prefix cache that costs more to build
// than one write saves shows up here, not in the With-only or steady-state
// benchmarks.

func newOnceBenchParent() *Logger {
	l := newWithBenchParent().With(
		String("k1", "v1"), String("k2", "v2"), String("k3", "v3"),
		String("k4", "v4"), String("k5", "v5"), Int("k6", 6),
		Int("k7", 7), Bool("k8", true), Float64("k9", 9.9), String("k10", "v10"),
	)
	l.Info("warm")
	return l
}

func BenchmarkWithOnce_TwoFieldsOnRoot(b *testing.B) {
	l := newWithBenchParent()
	b.ReportAllocs()
	for b.Loop() {
		l.With(String("service", "api"), String("region", "ap-southeast-2")).Info("request served")
	}
}

func BenchmarkWithOnce_RequestOnTenFieldParent(b *testing.B) {
	l := newOnceBenchParent()
	b.ReportAllocs()
	for b.Loop() {
		l.WithRequest("req-0123456789abcdef").Info("request served")
	}
}

func BenchmarkWithTwice_RequestOnTenFieldParent(b *testing.B) {
	l := newOnceBenchParent()
	b.ReportAllocs()
	for b.Loop() {
		c := l.WithRequest("req-0123456789abcdef")
		c.Info("request started")
		c.Info("request served")
	}
}

func BenchmarkWithSteady_TenFieldChild(b *testing.B) {
	l := newOnceBenchParent()
	b.ReportAllocs()
	for b.Loop() {
		l.Info("request served")
	}
}

func BenchmarkWithEight_RequestOnTenFieldParent(b *testing.B) {
	l := newOnceBenchParent()
	b.ReportAllocs()
	for b.Loop() {
		c := l.WithRequest("req-0123456789abcdef")
		for range 8 {
			c.Info("request step")
		}
	}
}

// Root logger with no base fields: the JSON write path with nothing cached.
func BenchmarkWithSteady_RootNoBaseFields(b *testing.B) {
	l := newWithBenchParent()
	b.ReportAllocs()
	for b.Loop() {
		l.Info("request served")
	}
}

// Control: console output only, so no prefix code runs on either side.
func BenchmarkWithControl_ConsoleOnlyInfo(b *testing.B) {
	l := New(WithDevelopment(), WithConsoleOutput(ioDiscardSink{}))
	b.ReportAllocs()
	for b.Loop() {
		l.Info("request served")
	}
}
