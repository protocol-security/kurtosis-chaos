package artifact_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/protocol-security/kurtosis-chaos/artifact"
	_ "github.com/protocol-security/kurtosis-chaos/artifact/collectors"
	"github.com/protocol-security/kurtosis-chaos/registry"
	"github.com/protocol-security/kurtosis-chaos/runtime"
)

type stubConfig struct{}

func stubDefaultConfig() stubConfig { return stubConfig{} }

func stubBuilder(_ stubConfig) (artifact.Collector, error) {
	return artifact.NewFuncCollector(func(_ context.Context, _ runtime.Reader, _ artifact.WriterFactory) error {
		return nil
	}), nil
}

func TestDefaultCollectorsRegistered(t *testing.T) {
	expectedDefaults := []string{
		"pod-summary",
		"pod-events",
		"pod-log",
	}

	t.Run("default collectors are registered", func(t *testing.T) {
		elems := artifact.GetRegistry().List(artifact.DefaultCollectorTag)
		require.NotEmpty(t, elems)

		names := make(map[string]bool)
		for _, elem := range elems {
			names[elem.Info.Name] = true
			require.Contains(t, elem.Info.Tags, artifact.DefaultCollectorTag)
			require.NotEmpty(t, elem.Info.Description)
		}

		for _, expected := range expectedDefaults {
			require.True(t, names[expected], "expected default collector %s not found", expected)
		}
	})

	t.Run("default collectors are buildable", func(t *testing.T) {
		for _, name := range expectedDefaults {
			c, err := registry.Build(artifact.GetRegistry(), name, nil)
			require.NoError(t, err, "failed to build %s", name)
			require.NotNil(t, c, "collector %s is nil", name)
		}
	})
}

func TestRegistryWrappers(t *testing.T) {
	err := artifact.Register(
		registry.Info{
			Name:        "test-wrapper-collector",
			Description: "Test collector",
			Tags:        []string{artifact.DefaultCollectorTag},
		},
		stubDefaultConfig,
		stubBuilder,
	)
	require.NoError(t, err)

	t.Run("Build", func(t *testing.T) {
		c, err := registry.Build(artifact.GetRegistry(), "test-wrapper-collector", nil)
		require.NoError(t, err)
		require.NotNil(t, c)
	})

	t.Run("GetInfo", func(t *testing.T) {
		elem, err := artifact.GetRegistry().Get("test-wrapper-collector")
		require.NoError(t, err)
		require.Equal(t, "test-wrapper-collector", elem.Info.Name)
		require.Contains(t, elem.Info.Tags, artifact.DefaultCollectorTag)
	})

	t.Run("List", func(t *testing.T) {
		all := artifact.GetRegistry().List()
		names := make(map[string]bool)
		for _, elem := range all {
			names[elem.Info.Name] = true
		}
		require.True(t, names["test-wrapper-collector"])
	})

	t.Run("ListByTag", func(t *testing.T) {
		elems := artifact.GetRegistry().List(artifact.DefaultCollectorTag)
		names := make(map[string]bool)
		for _, elem := range elems {
			names[elem.Info.Name] = true
			require.Contains(t, elem.Info.Tags, artifact.DefaultCollectorTag)
		}
		require.True(t, names["test-wrapper-collector"])
	})
}
