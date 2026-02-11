package testutil

import (
	"testing"

	"github.com/stretchr/testify/require"
	"sigs.k8s.io/yaml"
)

func TestNewPackageConfig_Default(t *testing.T) {
	config := NewPackageConfig()

	require.Len(t, config.GetServiceNames(), 2)
	require.Equal(t,
		[]string{"server-1", "server-2"}, config.GetServiceNames(),
	)

	configStr := config.String()
	require.Contains(t, configStr, "server-1")
	require.Contains(t, configStr, "server-2")
	require.Contains(t, configStr, "nginx:latest")
}

func TestNewPackageConfig_WithServers(t *testing.T) {
	config := NewPackageConfig(WithServers(3))

	require.Len(t, config.GetServiceNames(), 3)
	require.Equal(t,
		[]string{"server-1", "server-2", "server-3"},
		config.GetServiceNames(),
	)
}

func TestNewPackageConfig_WithCustomServers(t *testing.T) {
	config := NewPackageConfig(
		WithServer("frontend-1", WithLabel("tier", "frontend")),
		WithServer("backend-1", WithLabel("tier", "backend")),
	)

	require.Len(t, config.GetServiceNames(), 2)
	require.Equal(t,
		[]string{"frontend-1", "backend-1"}, config.GetServiceNames(),
	)

	info, ok := config.GetServiceByName("frontend-1")
	require.True(t, ok)
	require.Equal(t, "frontend", info.Labels["tier"])

	info, ok = config.GetServiceByName("backend-1")
	require.True(t, ok)
	require.Equal(t, "backend", info.Labels["tier"])
}

func TestNewPackageConfig_WithLabels(t *testing.T) {
	config := NewPackageConfig(
		WithServer("server-1", WithLabels(map[string]string{
			"tier":        "frontend",
			"environment": "test",
			"version":     "v1",
		})),
	)

	info, ok := config.GetServiceByName("server-1")
	require.True(t, ok)
	require.Equal(t, "frontend", info.Labels["tier"])
	require.Equal(t, "test", info.Labels["environment"])
	require.Equal(t, "v1", info.Labels["version"])
}

func TestNewPackageConfig_GetServicesByLabel(t *testing.T) {
	config := NewPackageConfig(
		WithServer("web-1", WithLabel("tier", "frontend")),
		WithServer("web-2", WithLabel("tier", "frontend")),
		WithServer("api-1", WithLabel("tier", "backend")),
	)

	frontends := config.GetServicesByLabel("tier", "frontend")
	require.ElementsMatch(t, []string{"web-1", "web-2"}, frontends)

	backends := config.GetServicesByLabel("tier", "backend")
	require.Equal(t, []string{"api-1"}, backends)
}

func TestNewPackageConfig_StringIsValidYAML(t *testing.T) {
	config := NewPackageConfig(
		WithServer("web-1",
			WithLabel("tier", "frontend"),
			WithLabel("component", "web"),
		),
		WithServer("api-1", WithLabels(map[string]string{
			"tier":      "backend",
			"component": "api",
		})),
	)

	var parsed packageSpec
	err := yaml.Unmarshal([]byte(config.String()), &parsed)
	require.NoError(t, err)

	require.Equal(t, GetTestPackageID(), parsed.Package)
	require.Len(t, parsed.Services, 2)

	require.Equal(t, "web-1", parsed.Services[0].Name)
	require.Equal(t, defaultImage, parsed.Services[0].Image)
	require.Equal(t, defaultPortNum, parsed.Services[0].Ports[defaultPortName])
	require.Equal(t, "frontend", parsed.Services[0].Labels["tier"])

	require.Equal(t, "api-1", parsed.Services[1].Name)
	require.Equal(t, "backend", parsed.Services[1].Labels["tier"])
	require.Equal(t, "api", parsed.Services[1].Labels["component"])
}
