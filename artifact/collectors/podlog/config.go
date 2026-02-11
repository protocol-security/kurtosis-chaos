package podlog

const (
	// CollectorName is the registry name for the pod log collector.
	CollectorName        = "pod-log"
	collectorDescription = "Streams logs from all containers, reconnecting on stream breaks"
)

// Config for the pod log collector.
type Config struct{}

// DefaultConfig returns the default configuration.
func DefaultConfig() Config {
	return Config{}
}
