//go:build !race

package slogbridge_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	velocity "github.com/tensorfoundrylabs/velocity/v2"
	"github.com/tensorfoundrylabs/velocity/v2/slogbridge"
)

// Excluded under -race: the detector makes sync.Pool allocate on every
// operation, so a zero-allocation assertion cannot hold there.

func TestSlogContextFields_OneFieldExtractorAllocatesNothing(t *testing.T) {
	// Not parallel: AllocsPerRun is process-wide.
	type idKey struct{}
	l := velocity.New(velocity.WithProduction(), velocity.WithStructuredOutput(discardSink{}))
	h := slogbridge.NewHandler(l).WithContextFields(func(ctx context.Context, dst []velocity.Field) []velocity.Field {
		if id, ok := ctx.Value(idKey{}).(string); ok {
			return append(dst, velocity.String("request_id", id))
		}
		return dst
	})
	ctx := context.WithValue(context.Background(), idKey{}, "req-123")
	rec := slog.NewRecord(time.Unix(1, 0), slog.LevelInfo, "msg", 0)
	allocs := testing.AllocsPerRun(200, func() { _ = h.Handle(ctx, rec) })
	if allocs != 0 {
		t.Fatalf("one-field extractor costs %v allocs per record, want 0", allocs)
	}
}

type discardSink struct{}

func (discardSink) Write(p []byte) (int, error) { return len(p), nil }
