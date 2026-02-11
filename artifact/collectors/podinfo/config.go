package podinfo

const (
	// CollectorName is the registry name for the pod summary collector.
	CollectorName = "pod-summary"

	collectorDescription = "Collects pod specifications from all pods in the namespace"
)

// Config defines the configuration for the pod summary collector.
type Config struct {
	// Future configuration fields can be added here
}

// DefaultConfig returns the default configuration for the pod summary collector.
func DefaultConfig() Config {
	return Config{}
}
