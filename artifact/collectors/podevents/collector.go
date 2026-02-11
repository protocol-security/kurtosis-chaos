package podevents

import (
	"context"
	"fmt"
	"io"
	"time"

	"golang.org/x/time/rate"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"

	"github.com/protocol-security/kurtosis-chaos/artifact"
	"github.com/protocol-security/kurtosis-chaos/logging"
	"github.com/protocol-security/kurtosis-chaos/registry"
	"github.com/protocol-security/kurtosis-chaos/runtime"
)

const (
	retryInterval = 20 * time.Second
	retryBurst    = 2
)

// NewRecorder creates a pod events recorder.
func NewRecorder(_ Config) (artifact.Collector, error) {
	return &EventRecorder{
		writers: make(map[string]io.WriteCloser),
	}, nil
}

// EventRecorder watches Kubernetes pod events and writes each as a multi-document YAML file
// per pod. Start launches the watch loop; Stop cancels and waits for it to drain.
type EventRecorder struct {
	writers map[string]io.WriteCloser
	cancel  context.CancelFunc
	done    chan struct{}
	err     error
}

var yamlDocSeparator = []byte("---\n")

// Start launches the event watch loop in a background goroutine.
func (r *EventRecorder) Start(ctx context.Context, rt runtime.Reader, wf artifact.WriterFactory) error {
	ctx, r.cancel = context.WithCancel(ctx)
	r.done = make(chan struct{})
	go func() {
		defer close(r.done)
		r.err = r.run(ctx, rt, wf)
	}()
	return nil
}

// Stop cancels the watch loop and waits for it to drain or the deadline to expire.
func (r *EventRecorder) Stop(ctx context.Context) error {
	r.cancel()
	select {
	case <-r.done:
		return r.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// run watches pod events and writes them immediately to per-pod YAML files. Blocks until
// the context is cancelled, reconnecting the watch with resourceVersion on breaks.
func (r *EventRecorder) run(
	ctx context.Context, rt runtime.Reader, wf artifact.WriterFactory,
) error {
	defer r.closeAll()

	log := logging.G(ctx).WithField(logging.ModuleKey, "pod-events-recorder")

	limiter := rate.NewLimiter(rate.Every(retryInterval), retryBurst)
	var resourceVersion string

	for {
		if ctx.Err() != nil {
			return nil
		}
		if err := limiter.Wait(ctx); err != nil {
			return nil
		}

		opts := metav1.ListOptions{FieldSelector: "involvedObject.kind=Pod"}
		if resourceVersion != "" {
			opts.ResourceVersion = resourceVersion
		}

		watcher, err := rt.WatchEvents(ctx, opts)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("watch events: %w", err)
		}

		for ev := range watcher.ResultChan() {
			event, ok := ev.Object.(*corev1.Event)
			if !ok {
				continue
			}
			resourceVersion = event.ResourceVersion
			podName := event.InvolvedObject.Name

			if err := r.writeEvent(podName, event, wf); err != nil {
				log.WithError(err).WithField(logging.PodKey, podName).
					Warn("failed to write event")
			}
		}
		watcher.Stop()
	}
}

func (r *EventRecorder) writeEvent(
	podName string, event *corev1.Event, wf artifact.WriterFactory,
) error {
	w, exists := r.writers[podName]
	if !exists {
		var err error
		w, err = wf(podName + "-events.yaml")
		if err != nil {
			return fmt.Errorf("create writer for pod %q: %w", podName, err)
		}
		r.writers[podName] = w
	}

	data, err := yaml.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}

	if _, err := w.Write(yamlDocSeparator); err != nil {
		return fmt.Errorf("write separator: %w", err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("write event: %w", err)
	}
	return nil
}

func (r *EventRecorder) closeAll() {
	for _, w := range r.writers {
		w.Close() //nolint:errcheck,gosec // best-effort cleanup during shutdown
	}
}

func init() {
	artifact.MustRegister(
		registry.Info{
			Name:        CollectorName,
			Description: collectorDescription,
			Tags:        []string{artifact.DefaultCollectorTag},
		},
		DefaultConfig,
		NewRecorder,
	)
}
