package health

import (
	registryapi "github.com/protocol-security/kurtosis-chaos/registry"
)

// Phase tags used to categorize metrics in the registry.
const (
	PreInjectionTag  = "pre-injection"
	PostInjectionTag = "post-injection"
	DefaultTag       = "default"
)

var metricRegistry registryapi.Registry[Metric]

func init() {
	metricRegistry = registryapi.New[Metric]()
}

// GetMetricRegistry returns the global health metric registry.
func GetMetricRegistry() registryapi.Registry[Metric] {
	return metricRegistry
}

// RegisterMetric registers a metric with the health registry.
func RegisterMetric[Config any](
	info registryapi.Info,
	defaultConfig func() Config,
	builder func(Config) (Metric, error),
	opts ...registryapi.Option,
) error {
	return metricRegistry.Register(
		info,
		registryapi.NewBuilder(defaultConfig, builder),
		opts...,
	)
}

// MustRegister calls RegisterMetric and panics on error.
func MustRegister[C any](
	info registryapi.Info,
	defaultConfig func() C,
	builder func(C) (Metric, error),
	opts ...registryapi.Option,
) {
	if err := RegisterMetric(info, defaultConfig, builder, opts...); err != nil {
		panic(err)
	}
}
