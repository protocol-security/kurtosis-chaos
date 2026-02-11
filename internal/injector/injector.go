// Package injector provides strategies for submitting Chaos Mesh workflows to a Kubernetes
// cluster and waiting for completion.
package injector

import (
	"context"
	"errors"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
)

// ErrWorkflowAborted is returned when a workflow's abort annotation is detected.
var ErrWorkflowAborted = errors.New("workflow was aborted")

// Injector submits a Chaos Mesh workflow to a cluster and waits for completion according to the
// implementation's strategy. The returned workflow may be non-nil even when an error is returned,
// reflecting a best-effort snapshot of the cluster state at the time of failure.
type Injector interface {
	Inject(ctx context.Context, wf *v1alpha1.Workflow) (*v1alpha1.Workflow, error)
}
