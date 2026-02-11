//nolint:errcheck // fake implementation for testing
package fake

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8sruntime "k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/rest"
	k8sclient "sigs.k8s.io/controller-runtime/pkg/client"
	k8sfakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"

	kurtosisfake "github.com/protocol-security/kurtosis-chaos/kurtosis/fake"
	api "github.com/protocol-security/kurtosis-chaos/runtime"
)

// Runtime is a fake implementation of runtime.Reader for testing.
type Runtime struct {
	*kurtosisfake.Client
	k8s             k8sclient.Client
	namespace       string
	podLogs         map[string]string
	previousPodLogs map[string]string

	// Error injection for runtime operations.
	GetPodError      error
	ListPodsError    error
	GetLogsError     error
	ListEventsError  error
	WatchEventsError error

	// EventWatcher overrides the default nop watcher returned by WatchEvents.
	EventWatcher watch.Interface
}

// RuntimeOption configures the fake Runtime.
type RuntimeOption func(*Runtime)

// NewRuntime creates a fake Runtime with the given enclave name.
func NewRuntime(enclaveName string, opts ...RuntimeOption) api.Reader {
	scheme := k8sruntime.NewScheme()
	_ = corev1.AddToScheme(scheme)

	r := &Runtime{
		Client:          kurtosisfake.NewClient(enclaveName),
		k8s:             k8sfakeclient.NewClientBuilder().WithScheme(scheme).Build(),
		namespace:       enclaveName,
		podLogs:         make(map[string]string),
		previousPodLogs: make(map[string]string),
	}

	for _, opt := range opts {
		opt(r)
	}

	return r
}

// WithPods pre-configures pods in the fake k8s client.
func WithPods(pods ...*corev1.Pod) RuntimeOption {
	return func(r *Runtime) {
		for _, pod := range pods {
			_ = r.k8s.Create(context.Background(), pod)
		}
	}
}

// WithEvents pre-configures events in the fake k8s client.
func WithEvents(events ...*corev1.Event) RuntimeOption {
	return func(r *Runtime) {
		for _, event := range events {
			_ = r.k8s.Create(context.Background(), event)
		}
	}
}

// WithPodLogs pre-configures pod log content.
func WithPodLogs(logs map[string]string) RuntimeOption {
	return func(r *Runtime) {
		for name, content := range logs {
			r.podLogs[name] = content
		}
	}
}

// WithPreviousPodLogs pre-configures previous pod log content.
func WithPreviousPodLogs(logs map[string]string) RuntimeOption {
	return func(r *Runtime) {
		for name, content := range logs {
			r.previousPodLogs[name] = content
		}
	}
}

// WithGetPodError configures GetPod to return an error.
func WithGetPodError(err error) RuntimeOption {
	return func(r *Runtime) { r.GetPodError = err }
}

// WithListPodsError configures ListPods to return an error.
func WithListPodsError(err error) RuntimeOption {
	return func(r *Runtime) { r.ListPodsError = err }
}

// WithGetLogsError configures GetLogs to return an error.
func WithGetLogsError(err error) RuntimeOption {
	return func(r *Runtime) { r.GetLogsError = err }
}

// WithListEventsError configures ListEvents to return an error.
func WithListEventsError(err error) RuntimeOption {
	return func(r *Runtime) { r.ListEventsError = err }
}

// WithWatchEventsError configures WatchEvents to return an error.
func WithWatchEventsError(err error) RuntimeOption {
	return func(r *Runtime) { r.WatchEventsError = err }
}

// WithEventWatcher injects a custom watcher for WatchEvents.
func WithEventWatcher(w watch.Interface) RuntimeOption {
	return func(r *Runtime) { r.EventWatcher = w }
}

// WithKurtosisClient allows customizing the embedded kurtosis client.
func WithKurtosisClient(c *kurtosisfake.Client) RuntimeOption {
	return func(r *Runtime) { r.Client = c }
}

// Get delegates to the k8s fake client, satisfying k8sclient.Reader.
func (r *Runtime) Get(
	ctx context.Context,
	key k8sclient.ObjectKey,
	obj k8sclient.Object,
	opts ...k8sclient.GetOption,
) error {
	return r.k8s.Get(ctx, key, obj, opts...)
}

// List delegates to the k8s fake client, satisfying k8sclient.Reader.
func (r *Runtime) List(
	ctx context.Context,
	list k8sclient.ObjectList,
	opts ...k8sclient.ListOption,
) error {
	return r.k8s.List(ctx, list, opts...)
}

// Namespace overrides the embedded Client's namespace.
func (r *Runtime) Namespace() string {
	return r.namespace
}

// GetPod returns a pod from the fake k8s client.
func (r *Runtime) GetPod(ctx context.Context, name string, _ metav1.GetOptions) (*corev1.Pod, error) {
	if r.GetPodError != nil {
		return nil, r.GetPodError
	}

	pod := &corev1.Pod{}
	err := r.k8s.Get(ctx, k8sclient.ObjectKey{
		Namespace: r.namespace,
		Name:      name,
	}, pod)
	if err != nil {
		return nil, err
	}

	return pod, nil
}

// ListPods returns all pods from the fake k8s client.
func (r *Runtime) ListPods(ctx context.Context, _ metav1.ListOptions) (*corev1.PodList, error) {
	if r.ListPodsError != nil {
		return nil, r.ListPodsError
	}

	podList := &corev1.PodList{}
	err := r.k8s.List(ctx, podList, k8sclient.InNamespace(r.namespace))
	if err != nil {
		return nil, err
	}

	return podList, nil
}

// GetLogs returns a mock rest.Request that streams log data.
func (r *Runtime) GetLogs(name string, opts *corev1.PodLogOptions) *rest.Request {
	logContent := r.podLogs[name]
	if opts != nil && opts.Previous {
		if r.previousPodLogs != nil {
			if prevContent, exists := r.previousPodLogs[name]; exists {
				logContent = prevContent
			}
		}
	}

	transport := &fakeLogTransport{
		content: logContent,
		err:     r.GetLogsError,
	}

	httpClient := &http.Client{Transport: transport}
	baseURL := &url.URL{Scheme: "http", Host: "fake"}
	restClient, _ := rest.NewRESTClient(
		baseURL, "", rest.ClientContentConfig{}, nil, httpClient,
	)

	return restClient.Get().
		Namespace(r.namespace).
		Resource("pods").
		Name(name).
		SubResource("log")
}

// ListEvents returns events from the fake k8s client.
func (r *Runtime) ListEvents(ctx context.Context, _ metav1.ListOptions) (*corev1.EventList, error) {
	if r.ListEventsError != nil {
		return nil, r.ListEventsError
	}

	eventList := &corev1.EventList{}
	err := r.k8s.List(ctx, eventList, k8sclient.InNamespace(r.namespace))
	if err != nil {
		return nil, err
	}

	return eventList, nil
}

// WatchEvents returns a watch on events. Returns the injected EventWatcher if set,
// otherwise a nop watcher that closes when the context is cancelled.
func (r *Runtime) WatchEvents(ctx context.Context, _ metav1.ListOptions) (watch.Interface, error) {
	if r.WatchEventsError != nil {
		return nil, r.WatchEventsError
	}
	if r.EventWatcher != nil {
		return r.EventWatcher, nil
	}
	w := watch.NewFake()
	go func() {
		<-ctx.Done()
		w.Stop()
	}()
	return w, nil
}

type fakeLogTransport struct {
	content string
	err     error
}

func (f *fakeLogTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if f.err != nil {
		return nil, f.err
	}

	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(f.content)),
		Header:     make(http.Header),
		Request:    req,
	}, nil
}
