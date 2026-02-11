package runtime

import (
	"context"
	"fmt"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8sruntime "k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/kubernetes"
	typedcorev1 "k8s.io/client-go/kubernetes/typed/core/v1"
	"k8s.io/client-go/rest"
	k8sclient "sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/protocol-security/kurtosis-chaos/kurtosis"
)

type runtime struct {
	kurtosis.Reader
	kClient         k8sclient.Reader
	podsInterface   typedcorev1.PodInterface
	eventsInterface typedcorev1.EventInterface
}

// Compile-time interface verification.
var (
	_ Reader       = (*runtime)(nil)
	_ PodReader    = (*runtime)(nil)
	_ LogStreamer  = (*runtime)(nil)
	_ EventWatcher = (*runtime)(nil)
)

func (r *runtime) Get(
	ctx context.Context,
	key k8sclient.ObjectKey,
	obj k8sclient.Object,
	opts ...k8sclient.GetOption,
) error {
	return r.kClient.Get(ctx, key, obj, opts...)
}

func (r *runtime) List(ctx context.Context, list k8sclient.ObjectList, opts ...k8sclient.ListOption) error {
	return r.kClient.List(ctx, list, opts...)
}

// NewReaderFromConfig creates a Reader from a REST config, registering the required K8s
// schemes and building both the controller-runtime client and the typed clientset.
func NewReaderFromConfig(enclaveName string, config *rest.Config) (Reader, error) {
	scheme := k8sruntime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("failed to add corev1 scheme: %w", err)
	}
	if err := v1alpha1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("failed to add chaos-mesh scheme: %w", err)
	}
	client, err := k8sclient.New(config, k8sclient.Options{})
	if err != nil {
		return nil, fmt.Errorf("creating controller-runtime client: %w", err)
	}
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("creating kubernetes clientset: %w", err)
	}
	return NewReader(enclaveName, client, clientset), nil
}

// NewReader creates a Reader from existing K8s clients.
func NewReader(enclaveName string, client k8sclient.Reader, clientset kubernetes.Interface) Reader {
	rt := &runtime{
		Reader:  kurtosis.NewReader(enclaveName),
		kClient: client,
	}
	ns := rt.Namespace()
	rt.podsInterface = clientset.CoreV1().Pods(ns)
	rt.eventsInterface = clientset.CoreV1().Events(ns)
	return rt
}

// GetLogs returns a request for streaming logs from the named pod.
func (r *runtime) GetLogs(name string, opts *corev1.PodLogOptions) *rest.Request {
	return r.podsInterface.GetLogs(name, opts)
}

// ListEvents returns events matching the list options.
func (r *runtime) ListEvents(ctx context.Context, o metav1.ListOptions) (*corev1.EventList, error) {
	return r.eventsInterface.List(ctx, o)
}

// ListPods returns pods matching the list options.
func (r *runtime) ListPods(ctx context.Context, o metav1.ListOptions) (*corev1.PodList, error) {
	return r.podsInterface.List(ctx, o)
}

// WatchEvents returns a watch on events matching the list options.
func (r *runtime) WatchEvents(ctx context.Context, o metav1.ListOptions) (watch.Interface, error) {
	return r.eventsInterface.Watch(ctx, o)
}

// GetPod retrieves a pod by name from the enclave's namespace.
func (r *runtime) GetPod(ctx context.Context, name string, o metav1.GetOptions) (*corev1.Pod, error) {
	return r.podsInterface.Get(ctx, name, o)
}
