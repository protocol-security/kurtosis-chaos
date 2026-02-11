package chaos

import (
	"github.com/protocol-security/kurtosis-chaos/registry"
)

// Tag constants for categorizing generators by Chaos Mesh experiment type.
const (
	NetworkChaosTag = "network"
	StressChaosTag  = "stress"
	TimeChaosTag    = "time"
	PodChaosTag     = "pod"
	IOChaosTag      = "io"
)

var WorkflowGeneratorRegistry registry.Registry[WorkflowGenerator]

func init() {
	WorkflowGeneratorRegistry = registry.New[WorkflowGenerator]()
}

// GetWorkflowGeneratorRegistry returns the chaos generator registry.
func GetWorkflowGeneratorRegistry() registry.Registry[WorkflowGenerator] {
	return WorkflowGeneratorRegistry
}

// Register registers a generator with the registry.
func Register[C any](
	info registry.Info,
	defaultConfig func() C,
	builder func(C) (WorkflowGenerator, error),
	opts ...registry.Option,
) error {
	return WorkflowGeneratorRegistry.Register(
		info,
		registry.NewBuilder(defaultConfig, builder),
		opts...,
	)
}

// MustRegister calls Register and panics on error.
func MustRegister[C any](
	info registry.Info,
	defaultConfig func() C,
	builder func(C) (WorkflowGenerator, error),
	opts ...registry.Option,
) {
	if err := Register(info, defaultConfig, builder, opts...); err != nil {
		panic(err)
	}
}
