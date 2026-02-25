package e2e

import (
	"context"
	"testing"

	"github.com/protocol-security/kurtosis-chaos/kurtosis"
)

// CleanupEnclaves performs best-effort enclave destruction both immediately
// (to remove leftovers from prior failed runs) and via t.Cleanup (to handle
// the current run). Errors are silently ignored.
func CleanupEnclaves(t *testing.T, ctx context.Context, names ...string) {
	t.Helper()
	engine := kurtosis.NewEngine()
	for _, name := range names {
		_ = engine.DestroyEnclave(ctx, name)
	}
	t.Cleanup(func() {
		for _, name := range names {
			_ = engine.DestroyEnclave(ctx, name)
		}
	})
}
