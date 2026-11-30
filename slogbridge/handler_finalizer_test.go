package slogbridge_test

import (
	"io"
	"log/slog"
	"os"
	"os/exec"
	"runtime"
	"testing"

	velocity "github.com/tensorfoundrylabs/velocity/v2"
	"github.com/tensorfoundrylabs/velocity/v2/slogbridge"
)

const finalizerChildEnv = "SLOGBRIDGE_FINALIZER_CHILD"

// runtime.SetFinalizer needs a pointer to the start of an allocation and
// terminates the process, not the test, for an interior one, so the
// registrations run in a re-executed test binary. Handlers share an allocation
// with their binding state; the *Handler callers receive must be its first
// field, as it was before the state moved behind a pointer.
func TestHandlerAcceptsFinalizer(t *testing.T) {
	if mode := os.Getenv(finalizerChildEnv); mode != "" {
		l := velocity.New(velocity.WithStructuredOutput(io.Discard))
		switch mode {
		case "new":
			runtime.SetFinalizer(slogbridge.NewHandler(l), func(*slogbridge.Handler) {})
		case "derived":
			// WithAttrs(nil) and WithGroup("") return the receiver, so only a
			// real attribute and a real group name exercise a derived handler.
			parent := slogbridge.NewHandler(l)
			h, ok := parent.WithAttrs([]slog.Attr{slog.String("k", "v")}).(*slogbridge.Handler)
			if !ok {
				t.Fatal("WithAttrs did not return a *Handler")
			}
			if h == parent {
				t.Fatal("WithAttrs returned the parent, not a derived handler")
			}
			runtime.SetFinalizer(h, func(*slogbridge.Handler) {})
			g, ok := parent.WithGroup("g").(*slogbridge.Handler)
			if !ok {
				t.Fatal("WithGroup did not return a *Handler")
			}
			if g == parent {
				t.Fatal("WithGroup returned the parent, not a derived handler")
			}
			runtime.SetFinalizer(g, func(*slogbridge.Handler) {})
		}
		runtime.GC()
		return
	}

	for _, mode := range []string{"new", "derived"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestHandlerAcceptsFinalizer$") //nolint:gosec // re-executes this test binary
			cmd.Env = append(os.Environ(), finalizerChildEnv+"="+mode)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("registering a finalizer failed: %v\n%.800s", err, out)
			}
		})
	}
}
