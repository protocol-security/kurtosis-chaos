package testutil

import (
	"fmt"

	"github.com/protocol-security/kurtosis-chaos/kurtosis"
	"sigs.k8s.io/yaml"
)

const (
	defaultImage    = "nginx:latest"
	defaultPortName = "http"
	defaultPortNum  = 80
)

// packageSpec is the top-level YAML structure passed to the Starlark package.
type packageSpec struct {
	Package  string        `json:"package"`
	Services []serviceSpec `json:"services"`
}

// serviceSpec is the per-service YAML structure.
type serviceSpec struct {
	Name   string            `json:"name"`
	Image  string            `json:"image"`
	Ports  map[string]int    `json:"ports"`
	Labels map[string]string `json:"labels"`
}

// PackageConfig represents a Kurtosis package configuration.
type PackageConfig struct {
	services []serviceSpec
}

// ServiceInfo provides read-only service information.
type ServiceInfo struct {
	Name   string
	Labels map[string]string
}

// E2EConfig bundles a kurtosis.Config with the target enclave name for E2E setup helpers.
type E2EConfig struct {
	EnclaveName string
	kurtosis.Config
}

// PackageConfigOption configures the package config.
type PackageConfigOption func(*PackageConfig)

// ServiceOption configures a service.
type ServiceOption func(*serviceSpec)

// NewPackageConfig creates a Kurtosis package config with query capabilities.
// All services use nginx:latest on port 80 — callers only control names and
// labels. If no services are specified, creates a default two-service config.
func NewPackageConfig(opts ...PackageConfigOption) *PackageConfig {
	pc := &PackageConfig{}
	for _, opt := range opts {
		opt(pc)
	}
	if len(pc.services) == 0 {
		WithServers(2)(pc)
	}
	return pc
}

// AsKurtosisConfig pairs the package configuration with an enclave name for E2E setup helpers.
func (pc *PackageConfig) AsKurtosisConfig(enclaveName string) E2EConfig {
	return E2EConfig{
		EnclaveName: enclaveName,
		Config: kurtosis.Config{
			PackageID:     GetTestPackageID(),
			PackageConfig: pc.String(),
		},
	}
}

// String returns the YAML configuration passed to the Starlark package.
func (pc *PackageConfig) String() string {
	spec := packageSpec{
		Package:  GetTestPackageID(),
		Services: pc.services,
	}
	out, err := yaml.Marshal(spec)
	if err != nil {
		panic(fmt.Sprintf("testutil: marshal package config: %v", err))
	}
	return string(out)
}

// GetServiceNames returns all service names in order.
func (pc *PackageConfig) GetServiceNames() []string {
	names := make([]string, len(pc.services))
	for i, svc := range pc.services {
		names[i] = svc.Name
	}
	return names
}

// GetServiceByName returns service info if found.
func (pc *PackageConfig) GetServiceByName(name string) (ServiceInfo, bool) {
	for _, svc := range pc.services {
		if svc.Name == name {
			return ServiceInfo{
				Name:   svc.Name,
				Labels: svc.Labels,
			}, true
		}
	}
	return ServiceInfo{}, false
}

// GetServicesByLabel returns service names matching the label key/value pair.
func (pc *PackageConfig) GetServicesByLabel(key, value string) []string {
	var names []string
	for _, svc := range pc.services {
		if svc.Labels[key] == value {
			names = append(names, svc.Name)
		}
	}
	return names
}

// WithServers adds N services with default configuration (server-1, server-2, etc).
func WithServers(count int) PackageConfigOption {
	return func(pc *PackageConfig) {
		for i := 1; i <= count; i++ {
			pc.services = append(pc.services, newDefaultService(
				fmt.Sprintf("server-%d", i),
			))
		}
	}
}

// WithServer adds a named service with optional label overrides.
func WithServer(name string, opts ...ServiceOption) PackageConfigOption {
	return func(pc *PackageConfig) {
		svc := newDefaultService(name)
		for _, opt := range opts {
			opt(&svc)
		}
		pc.services = append(pc.services, svc)
	}
}

// WithLabel adds a label to a service.
func WithLabel(key, value string) ServiceOption {
	return func(s *serviceSpec) {
		s.Labels[key] = value
	}
}

// WithLabels adds multiple labels to a service.
func WithLabels(labels map[string]string) ServiceOption {
	return func(s *serviceSpec) {
		for k, v := range labels {
			s.Labels[k] = v
		}
	}
}

func newDefaultService(name string) serviceSpec {
	return serviceSpec{
		Name:  name,
		Image: defaultImage,
		Ports: map[string]int{defaultPortName: defaultPortNum},
		Labels: map[string]string{
			"app":  "test-server",
			"tier": "default",
		},
	}
}
