package artifact

import (
	"github.com/protocol-security/kurtosis-chaos/registry"
)

var collectorRegistry registry.Registry[Collector]

func init() {
	collectorRegistry = registry.New[Collector]()
}

// GetRegistry returns the global collector registry.
func GetRegistry() registry.Registry[Collector] {
	return collectorRegistry
}

// Register adds a collector builder to the global registry.
func Register[C any](
	info registry.Info,
	defaultConfig func() C,
	builder func(C) (Collector, error),
	opts ...registry.Option,
) error {
	return collectorRegistry.Register(info, registry.NewBuilder(defaultConfig, builder), opts...)
}

// MustRegister calls Register and panics on error.
func MustRegister[C any](
	info registry.Info,
	defaultConfig func() C,
	builder func(C) (Collector, error),
	opts ...registry.Option,
) {
	if err := Register(info, defaultConfig, builder, opts...); err != nil {
		panic(err)
	}
}
