//go:build !race

package velocity

import (
	"bytes"
	"context"
	"testing"
)

// The warm path is a pair of context lookups and an atomic load: no child
// derivation, so no allocation. Not parallel: AllocsPerRun is process-wide.
func TestFromContext_WarmPathAllocatesNothing(t *testing.T) {
	parent := ctxJSONLogger(&bytes.Buffer{})
	ctx := ContextWithFields(NewContext(context.Background(), parent), String("req", "r"))
	FromContext(ctx)
	if allocs := testing.AllocsPerRun(200, func() { _ = FromContext(ctx) }); allocs != 0 {
		t.Fatalf("warm FromContext allocates %v per call, want 0", allocs)
	}
}
