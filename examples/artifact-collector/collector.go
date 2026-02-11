// Package collector demonstrates a custom artifact collector that writes a YAML summary of
// Kurtosis service names.
package collector

import (
	"context"
	"fmt"

	"sigs.k8s.io/yaml"

	"github.com/protocol-security/kurtosis-chaos/artifact"
	"github.com/protocol-security/kurtosis-chaos/logging"
	"github.com/protocol-security/kurtosis-chaos/registry"
	"github.com/protocol-security/kurtosis-chaos/runtime"
)

const (
	// CollectorName is the registry key for this collector.
	CollectorName = "service-summary"

	collectorDescription = "Writes a YAML summary of Kurtosis service names"
	outputFilename       = "services.yaml"
)

func init() {
	artifact.MustRegister(
		registry.Info{
			Name:        CollectorName,
			Description: collectorDescription,
			Tags:        []string{"examples"},
		},
		defaultConfig,
		NewCollector,
	)
}

// Config for the service summary collector. Currently empty — exists for future extensibility.
// The registry calls defaultConfig before unmarshaling user JSON on top, so any fields the
// user omits keep their defaults.
type Config struct{}

func defaultConfig() Config { return Config{} }

// NewCollector creates a snapshot collector that writes service names to services.yaml.
func NewCollector(_ Config) (artifact.Collector, error) {
	return artifact.NewFuncCollector(collect), nil
}

// ServiceReport is the YAML structure written by this collector.
type ServiceReport struct {
	Enclave  string   `json:"enclave"`
	Services []string `json:"services"`
}

func collect(ctx context.Context, rt runtime.Reader, wf artifact.WriterFactory) (err error) {
	log := logging.G(ctx).WithField(logging.ModuleKey, CollectorName)

	names, err := rt.GetServiceNames(ctx)
	if err != nil {
		return fmt.Errorf("listing services: %w", err)
	}

	report := ServiceReport{Enclave: rt.EnclaveName(), Services: make([]string, len(names))}
	for i, n := range names {
		report.Services[i] = string(n)
	}

	data, err := yaml.Marshal(report)
	if err != nil {
		return fmt.Errorf("marshaling report: %w", err)
	}

	w, err := wf(outputFilename)
	if err != nil {
		return fmt.Errorf("creating writer: %w", err)
	}
	defer func() {
		if closeErr := w.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()

	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("writing report: %w", err)
	}

	log.WithField("count", len(names)).Debug("wrote service summary")
	return nil
}
