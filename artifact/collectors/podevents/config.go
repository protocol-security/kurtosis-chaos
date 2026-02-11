package podevents

const (
	// CollectorName is the registry name for the pod events collector.
	CollectorName = "pod-events"

	collectorDescription = "Watches Kubernetes events for all pods and writes " +
		"a per-pod ordered YAML list as events fire"
)

// Config defines the configuration for the pod events collector.
type Config struct {
	// Future configuration fields can be added here
}

// DefaultConfig returns the default configuration for the pod events collector.
func DefaultConfig() Config {
	return Config{}
}
