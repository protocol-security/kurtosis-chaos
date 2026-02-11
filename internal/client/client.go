package client

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8sclient "sigs.k8s.io/controller-runtime/pkg/client"
)

// Compile-time interface verification.
var _ ChaosClient = (*Client)(nil)

// WorkflowPhase represents the current state of a Chaos Mesh workflow.
type WorkflowPhase string

const (
	PhasePending      WorkflowPhase = "Pending"
	PhaseRunning      WorkflowPhase = "Running"
	PhaseAccomplished WorkflowPhase = "Accomplished"
	PhaseAborted      WorkflowPhase = "Aborted"
)

// WorkflowStatus contains the parsed status of a Chaos Mesh workflow.
type WorkflowStatus struct {
	Phase     WorkflowPhase
	StartTime *metav1.Time
	EndTime   *metav1.Time
}

// Client provides access to Chaos Mesh workflow resources.
type Client struct {
	k8sClient k8sclient.Client
}

// NewClient creates a Client from a controller-runtime client.
func NewClient(k8sClient k8sclient.Client) *Client {
	return &Client{k8sClient: k8sClient}
}

// CreateWorkflow submits a workflow to the cluster.
func (c *Client) CreateWorkflow(ctx context.Context, wf *v1alpha1.Workflow) error {
	return c.k8sClient.Create(ctx, wf)
}

// GetWorkflow retrieves a workflow by namespace and name.
func (c *Client) GetWorkflow(ctx context.Context, namespace, name string) (*v1alpha1.Workflow, error) {
	wf := &v1alpha1.Workflow{}
	key := k8sclient.ObjectKey{Namespace: namespace, Name: name}
	if err := c.k8sClient.Get(ctx, key, wf); err != nil {
		return nil, err
	}
	return wf, nil
}

// ListWorkflows returns all workflows in a namespace.
func (c *Client) ListWorkflows(ctx context.Context, namespace string) ([]v1alpha1.Workflow, error) {
	list := &v1alpha1.WorkflowList{}
	if err := c.k8sClient.List(ctx, list, k8sclient.InNamespace(namespace)); err != nil {
		return nil, err
	}
	return list.Items, nil
}

// AbortWorkflow sets the abort annotation on a workflow.
func (c *Client) AbortWorkflow(ctx context.Context, namespace, name string) error {
	wf := &v1alpha1.Workflow{}
	key := k8sclient.ObjectKey{Namespace: namespace, Name: name}
	if err := c.k8sClient.Get(ctx, key, wf); err != nil {
		return fmt.Errorf("getting workflow: %w", err)
	}
	base := k8sclient.MergeFrom(wf.DeepCopy())
	if wf.Annotations == nil {
		wf.Annotations = make(map[string]string)
	}
	wf.Annotations[v1alpha1.WorkflowAnnotationAbort] = "true"
	if err := c.k8sClient.Patch(ctx, wf, base); err != nil {
		return fmt.Errorf("patching abort annotation: %w", err)
	}
	return nil
}

// ExtractStatus derives a WorkflowStatus from a raw workflow object.
func ExtractStatus(wf *v1alpha1.Workflow) WorkflowStatus {
	ws := WorkflowStatus{
		Phase:     PhasePending,
		StartTime: wf.Status.StartTime,
		EndTime:   wf.Status.EndTime,
	}

	if wf.Annotations[v1alpha1.WorkflowAnnotationAbort] == "true" {
		ws.Phase = PhaseAborted
		return ws
	}

	scheduled := corev1.ConditionFalse
	accomplished := corev1.ConditionFalse
	for _, cond := range wf.Status.Conditions {
		if cond.Type == v1alpha1.WorkflowConditionScheduled {
			scheduled = cond.Status
		}
		if cond.Type == v1alpha1.WorkflowConditionAccomplished {
			accomplished = cond.Status
		}
	}

	switch {
	case scheduled == corev1.ConditionTrue && accomplished == corev1.ConditionTrue:
		ws.Phase = PhaseAccomplished
	case scheduled == corev1.ConditionTrue:
		ws.Phase = PhaseRunning
	}

	return ws
}

// ResolveConfigPath returns the kubeconfig file path. It checks the explicit configPath first,
// then the KUBECONFIG environment variable, and falls back to ~/.kube/config.
func ResolveConfigPath(configPath string) string {
	if configPath != "" {
		return configPath
	}
	if path := os.Getenv("KUBECONFIG"); path != "" {
		return path
	}
	return filepath.Join(os.Getenv("HOME"), ".kube", "config")
}
