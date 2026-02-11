// Package generator demonstrates a custom workflow generator that kills a randomly selected
// Kurtosis service. It registers itself under the "examples" tag so it is not included in
// default builds — import it with a blank import to activate:
//
//	import _ "github.com/protocol-security/kurtosis-chaos/examples/workflow-generator"
package generator

import (
	"context"
	"fmt"
	"time"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	"github.com/sirupsen/logrus"

	"github.com/protocol-security/kurtosis-chaos/chaos"
	"github.com/protocol-security/kurtosis-chaos/logging"
	"github.com/protocol-security/kurtosis-chaos/registry"
	"github.com/protocol-security/kurtosis-chaos/runtime"
	"github.com/protocol-security/kurtosis-chaos/value"
)

const (
	// GeneratorName is the registry key for this generator.
	GeneratorName = "service-pod-kill"

	// ExamplesTag is the tag used for example generators. Example generators are not included
	// in default builds — they must be explicitly included via tag or name.
	ExamplesTag = "examples"

	generatorDescription = "Kills a randomly selected Kurtosis service pod"

	defaultDuration    = 10 * time.Second
	defaultGracePeriod = 0
)

func init() {
	chaos.MustRegister(
		registry.Info{
			Name:        GeneratorName,
			Description: generatorDescription,
			Tags:        []string{ExamplesTag},
		},
		defaultConfig,
		NewGenerator,
	)
}

// Config controls the pod-kill parameters.
type Config struct {
	// Duration is how long the pod-kill template runs. Defaults to 10s.
	Duration value.Duration `json:"duration"`

	// GracePeriod is the shutdown grace period before force-killing the pod. Defaults to 0
	// (immediate kill).
	GracePeriod value.Duration `json:"grace-period"`
}

// defaultConfig returns populated defaults so the registry can unmarshal user JSON on top.
// Any fields the user omits keep their defaults.
func defaultConfig() Config {
	return Config{
		Duration:    value.NewDuration(defaultDuration),
		GracePeriod: value.NewDuration(defaultGracePeriod),
	}
}

type generator struct {
	duration    value.Duration
	gracePeriod value.Duration
}

// NewGenerator creates a workflow generator that kills a randomly selected service pod.
func NewGenerator(cfg Config) (chaos.WorkflowGenerator, error) {
	return &generator{
		duration:    cfg.Duration,
		gracePeriod: cfg.GracePeriod,
	}, nil
}

// Generate discovers Kurtosis services, picks one at random, and returns a pod-kill workflow
// targeting that service's pod.
func (g *generator) Generate(ctx context.Context, rt runtime.Reader) (*v1alpha1.Workflow, error) {
	log := logging.G(ctx).WithFields(logrus.Fields{
		logging.ModuleKey: GeneratorName,
		logging.MethodKey: "Generate",
	})

	svcNames, err := rt.GetServiceNames(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing services: %w", err)
	}
	if len(svcNames) == 0 {
		return nil, fmt.Errorf("no services found in enclave %s", rt.EnclaveName())
	}

	// Sample a random index from the service list using the value package's range type.
	maxIdx := uint(len(svcNames) - 1) //nolint:gosec // len > 0 checked above
	idxRange, err := value.NewValueRange(uint(0), maxIdx)
	if err != nil {
		return nil, fmt.Errorf("creating index range: %w", err)
	}
	target := string(svcNames[idxRange.Sample()])

	log.WithField(logging.ServiceKey, target).Info("selected service for pod-kill")

	template := chaos.NewTemplateConfig(
		fmt.Sprintf("kill-%s", target),
		g.duration,
		chaos.NewPodKill(
			chaos.SelectByNames(target),
			g.gracePeriod,
		),
	)

	wfCfg, err := chaos.NewWorkflowConfigBuilder().
		AddTemplate(template).
		Build(fmt.Sprintf("%s-%s", GeneratorName, target), v1alpha1.TypeSerial)
	if err != nil {
		return nil, fmt.Errorf("building workflow config: %w", err)
	}

	wf, err := wfCfg.Generate(ctx, rt)
	if err != nil {
		return nil, fmt.Errorf("generating workflow: %w", err)
	}

	log.WithField(logging.WorkflowKey, wf.Name).Debug("generated pod-kill workflow")
	return wf, nil
}
