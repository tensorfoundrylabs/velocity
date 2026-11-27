package slogbridge_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	velocity "github.com/tensorfoundrylabs/velocity/v2"
	"github.com/tensorfoundrylabs/velocity/v2/slogbridge"
)

// poisonWide pools an entry that held more than 64 fields. Release used to
// pool it with nil Fields, which the handler then indexed. Each helper loops
// because sync.Pool hands back the poisoned entry only some of the time under
// the race detector.
func poisonWide() {
	e := velocity.GetEntry()
	for i := range 65 {
		e.Fields = append(e.Fields, velocity.Int("k", i))
	}
	e.Release()
}

func appendTrace(_ context.Context, sink slogbridge.FieldSink) {
	sink.Add(velocity.String("trace_id", "abc"))
}

func newPoolLogger(buf *bytes.Buffer) *velocity.Logger {
	return velocity.New(velocity.WithProduction(), velocity.WithStructuredOutput(buf))
}

func TestSlogContextFields_AfterWideRecord_NoPanic(t *testing.T) {
	var buf bytes.Buffer
	l := newPoolLogger(&buf)
	t.Cleanup(func() { _ = l.Close() })
	sl := slog.New(slogbridge.NewHandler(l).WithContextFields(appendTrace))
	for range 200 {
		poisonWide()
		sl.Info("after wide")
	}
	if got := strings.Count(buf.String(), `"trace_id":"abc"`); got != 200 {
		t.Fatalf("trace_id present on %d of 200 records", got)
	}
}

func TestSlogContextFields_StaticExtractorAfterWideRecord_NoPanic(t *testing.T) {
	var buf bytes.Buffer
	l := newPoolLogger(&buf)
	t.Cleanup(func() { _ = l.Close() })
	static := []velocity.Field{velocity.String("static", "v")}
	h := slogbridge.NewHandler(l).WithContextFields(func(_ context.Context, sink slogbridge.FieldSink) { sink.AddAll(static...) })
	sl := slog.New(h)
	for range 200 {
		poisonWide()
		sl.Info("after wide", "a", 1)
	}
	if got := strings.Count(buf.String(), `"static":"v"`); got != 200 {
		t.Fatalf("static extractor field present on %d of 200 records", got)
	}
}

func TestSlogContextFields_WideSlogRecord(t *testing.T) {
	var buf bytes.Buffer
	l := newPoolLogger(&buf)
	t.Cleanup(func() { _ = l.Close() })
	sl := slog.New(slogbridge.NewHandler(l).WithContextFields(appendTrace))
	attrs := make([]any, 0, 140)
	for i := range 70 {
		attrs = append(attrs, fmt.Sprintf("k%d", i), i)
	}
	for range 50 {
		sl.Info("wide", attrs...)
	}
	for range 200 {
		sl.Info("narrow", "a", 1)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 250 {
		t.Fatalf("got %d records, want 250", len(lines))
	}
	for i, line := range lines {
		if strings.Count(line, `"trace_id"`) != 1 {
			t.Fatalf("record %d has trace_id %d times: %s", i, strings.Count(line, `"trace_id"`), line)
		}
	}
}

// One wide record must not leave the pool in a state that breaks every record
// after it.
func TestSlogContextFields_WideRecordDoesNotPersist(t *testing.T) {
	var buf bytes.Buffer
	l := newPoolLogger(&buf)
	t.Cleanup(func() { _ = l.Close() })
	sl := slog.New(slogbridge.NewHandler(l).WithContextFields(appendTrace))
	poisonWide()
	for range 500 {
		sl.Info("ordinary")
	}
	if got := strings.Count(buf.String(), `"trace_id":"abc"`); got != 500 {
		t.Fatalf("trace_id on %d of 500 records", got)
	}
}

// A slice the extractor owns and adds via AddAll is copied whatever WithAttrs
// put in front of it: every field appears exactly once, in order, and the
// extractor's storage (including spare capacity) is never written to.
func TestSlogContextFields_StaticExtractorMatrix(t *testing.T) {
	for attrs := range 4 {
		for staticLen := 1; staticLen <= 3; staticLen++ {
			t.Run(fmt.Sprintf("attrs%d_static%d", attrs, staticLen), func(t *testing.T) {
				var buf bytes.Buffer
				l := newPoolLogger(&buf)
				t.Cleanup(func() { _ = l.Close() })
				static := make([]velocity.Field, staticLen, 16)
				var want []string
				for i := range static {
					static[i] = velocity.String(fmt.Sprintf("s%d", i), "v")
				}
				h := slogbridge.NewHandler(l).WithContextFields(func(_ context.Context, sink slogbridge.FieldSink) { sink.AddAll(static...) })
				var sh slog.Handler = h
				if attrs > 0 {
					as := make([]slog.Attr, attrs)
					for i := range as {
						as[i] = slog.String(fmt.Sprintf("w%d", i), "v")
						want = append(want, fmt.Sprintf(`"w%d":"v"`, i))
					}
					sh = h.WithAttrs(as)
				}
				for i := range staticLen {
					want = append(want, fmt.Sprintf(`"s%d":"v"`, i))
				}
				want = append(want, `"rec":1`)
				slog.New(sh).Info("m", "rec", 1)
				out := buf.String()
				last := -1
				for _, w := range want {
					if strings.Count(out, w) != 1 {
						t.Fatalf("%s not exactly once: %s", w, out)
					}
					if i := strings.Index(out, w); i < last {
						t.Fatalf("%s out of order: %s", w, out)
					} else {
						last = i
					}
				}
				if static[:cap(static)][staticLen].Key != "" {
					t.Fatal("extractor spare capacity was written into")
				}
			})
		}
	}
}

// An extractor adding many fields outgrows the entry's default capacity; each
// field must still appear exactly once, in order, after the WithAttrs fields.
func TestSlogContextFields_GrowingExtractor(t *testing.T) {
	var buf bytes.Buffer
	l := newPoolLogger(&buf)
	t.Cleanup(func() { _ = l.Close() })
	grow := func(_ context.Context, sink slogbridge.FieldSink) {
		for i := range 20 {
			sink.Add(velocity.Int(fmt.Sprintf("g%d", i), i))
		}
	}
	h := slogbridge.NewHandler(l).WithContextFields(grow).WithAttrs([]slog.Attr{slog.String("first", "x")})
	slog.New(h).Info("m", "last", 1)
	out := buf.String()
	for _, k := range []string{`"first":"x"`, `"g0":0`, `"g19":19`, `"last":1`} {
		if strings.Count(out, k) != 1 {
			t.Fatalf("%s not exactly once: %s", k, out)
		}
	}
	if strings.Index(out, `"first"`) > strings.Index(out, `"g0"`) || strings.Index(out, `"g19"`) > strings.Index(out, `"last"`) {
		t.Fatalf("order broken: %s", out)
	}
}

// The documented pattern: an extractor adds a slice it built itself, record
// after record. It must stay intact and appear on every record.
func TestSlogContextFields_ReturnedStaticSliceStaysIntact(t *testing.T) {
	var buf bytes.Buffer
	l := newPoolLogger(&buf)
	t.Cleanup(func() { _ = l.Close() })
	static := []velocity.Field{velocity.String("tenant", "acme"), velocity.Int("shard", 7)}
	h := slogbridge.NewHandler(l).WithContextFields(func(_ context.Context, sink slogbridge.FieldSink) { sink.AddAll(static...) })
	sl := slog.New(h)
	for range 200 {
		sl.Info("m", "rec", 1)
	}
	if got := strings.Count(buf.String(), `"tenant":"acme","shard":7`); got != 200 {
		t.Fatalf("static fields present on %d of 200 records", got)
	}
	if static[0].Key != "tenant" || static[1].Key != "shard" {
		t.Fatalf("static slice was modified: %v", static)
	}
}

// A sink kept past the call must be inert: writing through it later must never
// reach a pooled entry. The retained sink is used after the record completes and
// while other records are in flight.
func TestSlogContextFields_StaleSinkIsNoOp(t *testing.T) {
	var buf bytes.Buffer
	l := newPoolLogger(&buf)
	t.Cleanup(func() { _ = l.Close() })
	var kept slogbridge.FieldSink
	h := slogbridge.NewHandler(l).WithContextFields(func(_ context.Context, sink slogbridge.FieldSink) {
		kept = sink
		sink.Add(velocity.String("live", "yes"))
	})
	sl := slog.New(h)
	sl.Info("first")
	for range 100 {
		kept.Add(velocity.String("stale", "x"))
		kept.AddAll(velocity.String("stale2", "x"))
		sl.Info("next")
	}
	if strings.Contains(buf.String(), "stale") {
		t.Fatalf("stale sink wrote into a later record: %s", buf.String())
	}
	if got := strings.Count(buf.String(), `"live":"yes"`); got != 101 {
		t.Fatalf("live field on %d of 101 records", got)
	}
	var zero slogbridge.FieldSink
	zero.Add(velocity.String("k", "v")) // the zero value must not panic
}
