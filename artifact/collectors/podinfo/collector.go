package podinfo

import (
	"context"
	"fmt"
	"io"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"

	"github.com/protocol-security/kurtosis-chaos/artifact"
	"github.com/protocol-security/kurtosis-chaos/logging"
	"github.com/protocol-security/kurtosis-chaos/registry"
	"github.com/protocol-security/kurtosis-chaos/runtime"
)

const (
	// SummaryFilename is the output filename for the pod summary.
	SummaryFilename = "pod-specs.yaml"
)

// PodsReport contains the specifications of all pods in the namespace.
type PodsReport struct {
	Pods map[string]v1.PodSpec `json:"pods"`
}

// NewCollector creates a pod summary collector.
func NewCollector(_ Config) (artifact.Collector, error) {
	return artifact.NewFuncCollector(startCollector), nil
}

func startCollector(ctx context.Context, rt runtime.Reader, wf artifact.WriterFactory) (err error) {
	writer, err := wf(SummaryFilename)
	if err != nil {
		return fmt.Errorf("create writer: %w", err)
	}
	defer func() {
		if closeErr := writer.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()
	return collect(ctx, rt, writer)
}

func collect(ctx context.Context, rt runtime.Reader, writer io.WriteCloser) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	log := logging.G(ctx).WithField(logging.ModuleKey, "pod-spec-collector")
	log.Trace("collecting artifact")

	report := &PodsReport{Pods: make(map[string]v1.PodSpec)}

	pods, err := rt.ListPods(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("list pods: %w", err)
	}

	for i := range pods.Items {
		report.Pods[pods.Items[i].Name] = pods.Items[i].Spec
	}

	data, err := yaml.Marshal(report)
	if err != nil {
		return fmt.Errorf("marshal pod spec: %w", err)
	}

	if _, err := writer.Write(data); err != nil {
		return fmt.Errorf("write pod spec: %w", err)
	}
	return nil
}

func init() {
	artifact.MustRegister(
		registry.Info{
			Name:        CollectorName,
			Description: collectorDescription,
			Tags:        []string{artifact.DefaultCollectorTag},
		},
		DefaultConfig,
		NewCollector,
	)
}
