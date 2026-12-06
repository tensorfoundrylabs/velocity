package slogbridge_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"runtime"
	"strings"
	"testing"

	velocity "github.com/tensorfoundrylabs/velocity/v2"
	slogbridge "github.com/tensorfoundrylabs/velocity/v2/slogbridge"
)

// Each slog call site must report its own file and line, on the first record
// (a cache miss) and on repeats (hits), including through With and WithGroup
// derived loggers, and distinct sites must not bleed into each other.
func TestSlogHandler_CallerLineMatchesCallSite(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	l := velocity.New(
		velocity.WithProduction(),
		velocity.WithStructuredOutput(&buf),
		velocity.WithLevels(velocity.LevelDebug),
		velocity.WithCaller(true),
	)
	sl := slogbridge.NewLogger(l)
	derived := sl.With("k", "v").WithGroup("g")
	ctx := context.Background()

	last := func() (string, int) {
		lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
		var rec struct {
			Caller string `json:"caller"`
			Line   int    `json:"line"`
		}
		if err := json.Unmarshal([]byte(lines[len(lines)-1]), &rec); err != nil {
			t.Fatalf("bad JSON %q: %v", lines[len(lines)-1], err)
		}
		return rec.Caller, rec.Line
	}
	sites := []func() int{
		func() int { _, _, ln, _ := runtime.Caller(0); sl.Info("a"); return ln },
		func() int { _, _, ln, _ := runtime.Caller(0); derived.Warn("b", "x", 1); return ln },
		func() int { _, _, ln, _ := runtime.Caller(0); sl.LogAttrs(ctx, slog.LevelError, "c"); return ln },
	}
	for pass := range 3 {
		for i, site := range sites {
			want := site()
			file, line := last()
			if file != "handler_caller_test.go" || line != want {
				t.Errorf("pass %d site %d: got %s:%d, want handler_caller_test.go:%d", pass, i, file, line, want)
			}
		}
	}
}
