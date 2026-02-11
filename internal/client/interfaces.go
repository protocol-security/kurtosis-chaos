package client

import (
	"context"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
)

// ChaosWriter submits and modifies Chaos Mesh workflows.
type ChaosWriter interface {
	CreateWorkflow(ctx context.Context, wf *v1alpha1.Workflow) error
	AbortWorkflow(ctx context.Context, namespace, name string) error
}

// ChaosReader retrieves Chaos Mesh workflows.
type ChaosReader interface {
	GetWorkflow(ctx context.Context, namespace, name string) (*v1alpha1.Workflow, error)
	ListWorkflows(ctx context.Context, namespace string) ([]v1alpha1.Workflow, error)
}

// ChaosClient combines read and write access to Chaos Mesh resources.
type ChaosClient interface {
	ChaosReader
	ChaosWriter
}
