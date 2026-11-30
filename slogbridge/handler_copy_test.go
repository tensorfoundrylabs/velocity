package slogbridge_test

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	velocity "github.com/tensorfoundrylabs/velocity/v2"
	slogbridge "github.com/tensorfoundrylabs/velocity/v2/slogbridge"
)

// Handler is exported, so callers may copy it by value (as v2.3.0 allowed:
// every field was immutable). The copy below also makes go vet's copylocks
// check cover it: a Handler holding atomics directly fails vet here.
// -race covers the other half: Handle on the original must not write memory a
// copy reads.
func TestHandler_ValueCopyIsSafeDuringHandle(t *testing.T) {
	t.Parallel()
	l := velocity.New(velocity.WithStructuredOutput(io.Discard), velocity.WithConsoleOutput(nil))
	h, _ := slogbridge.NewHandler(l).WithAttrs([]slog.Attr{slog.String("svc", "x")}).(*slogbridge.Handler)
	rec := slog.NewRecord(time.Unix(1, 0), slog.LevelInfo, "m", 0)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for range 50 {
			_ = h.Handle(context.Background(), rec)
		}
	}()
	go func() {
		defer wg.Done()
		for range 50 {
			cp := *h
			_ = cp.Handle(context.Background(), rec)
		}
	}()
	wg.Wait()
}
