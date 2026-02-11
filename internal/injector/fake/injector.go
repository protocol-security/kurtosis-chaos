// Package fake provides test doubles for the injector package.
package fake

import (
	"context"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
)

// Injector is a test double for injector.Injector. Set InjectErr to control error behavior.
// Set Workflow to control the returned workflow state.
type Injector struct {
	InjectErr error
	Workflow  *v1alpha1.Workflow
}

// Inject returns the configured Workflow or InjectErr.
func (f *Injector) Inject(_ context.Context, _ *v1alpha1.Workflow) (*v1alpha1.Workflow, error) {
	if f.InjectErr != nil {
		return nil, f.InjectErr
	}
	return f.Workflow, nil
}

// CompletedWorkflow returns a workflow with Scheduled and Accomplished conditions set to True.
func CompletedWorkflow() *v1alpha1.Workflow {
	return &v1alpha1.Workflow{
		Status: v1alpha1.WorkflowStatus{
			Conditions: []v1alpha1.WorkflowCondition{
				{
					Type:   v1alpha1.WorkflowConditionScheduled,
					Status: corev1.ConditionTrue,
				},
				{
					Type:   v1alpha1.WorkflowConditionAccomplished,
					Status: corev1.ConditionTrue,
				},
			},
		},
	}
}
