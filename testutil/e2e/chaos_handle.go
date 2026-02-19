package e2e

import (
	"context"
	"fmt"
	"sync"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
)

// ChaosHandle tracks a non-blocking chaos injection. It is returned by
// [Environment.Inject] and provides methods to wait for completion or abort.
type ChaosHandle struct {
	mu     sync.Mutex
	wf     *v1alpha1.Workflow
	err    error
	done   chan struct{}
	cancel context.CancelFunc
}

// Done returns a channel that is closed when the injection completes
// (successfully or with an error). Use this in a select statement to
// check injection status without blocking.
func (h *ChaosHandle) Done() <-chan struct{} {
	return h.done
}

// Wait blocks until the chaos injection completes or the provided context
// is cancelled. Returns the final workflow state and any injection error.
func (h *ChaosHandle) Wait(ctx context.Context) (*v1alpha1.Workflow, error) {
	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("waiting for chaos injection: %w", ctx.Err())
	case <-h.done:
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.wf, h.err
	}
}

// Abort cancels the chaos injection context, which causes the underlying
// injector to abort the workflow via the Chaos Mesh API.
func (h *ChaosHandle) Abort() {
	h.cancel()
}
