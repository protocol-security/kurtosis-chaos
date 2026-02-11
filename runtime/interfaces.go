package runtime

import (
	"context"

	"github.com/kurtosis-tech/kurtosis/api/golang/core/lib/services"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/rest"
	k8sclient "sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/protocol-security/kurtosis-chaos/kurtosis"
)

// NamespaceProvider provides the enclave namespace.
type NamespaceProvider interface {
	Namespace() string
}

// ServiceLister provides Kurtosis service discovery.
type ServiceLister interface {
	GetServiceNames(ctx context.Context) ([]services.ServiceName, error)
}

// PodReader provides pod read operations.
type PodReader interface {
	GetPod(ctx context.Context, name string, opts metav1.GetOptions) (*corev1.Pod, error)
	ListPods(ctx context.Context, opts metav1.ListOptions) (*corev1.PodList, error)
}

// LogStreamer provides pod log streaming.
type LogStreamer interface {
	GetLogs(podName string, opts *corev1.PodLogOptions) *rest.Request
}

// EventWatcher provides event watching.
type EventWatcher interface {
	ListEvents(ctx context.Context, opts metav1.ListOptions) (*corev1.EventList, error)
	WatchEvents(ctx context.Context, opts metav1.ListOptions) (watch.Interface, error)
}

// Reader combines all runtime capabilities for plugin extensibility.
// Pass this to plugins for maximum extensibility.
// Internal consumers can declare tighter local interfaces for documentation.
type Reader interface {
	kurtosis.Reader
	k8sclient.Reader
	PodReader
	LogStreamer
	EventWatcher
}
