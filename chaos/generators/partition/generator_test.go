package partition

import (
	"context"
	"testing"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"

	"github.com/protocol-security/kurtosis-chaos/chaos"
	"github.com/protocol-security/kurtosis-chaos/runtime/fake"
	"github.com/protocol-security/kurtosis-chaos/value"
)

// newTestGenerator is a helper that creates a partition generator for testing.
func newTestGenerator(config *Config) (*partitionGenerator, error) {
	gen, err := NewPartitionGenerator(*config)
	if err != nil {
		return nil, err
	}
	return gen.(*partitionGenerator), nil //nolint:errcheck
}

// TestRegistration verifies the partition generator is registered.
func TestRegistration(t *testing.T) {
	t.Parallel()

	reg := chaos.GetWorkflowGeneratorRegistry()
	require.True(t, reg.Exists(GeneratorName))

	elem, err := reg.Get(GeneratorName)
	require.NoError(t, err)
	require.Equal(t, GeneratorName, elem.Info.Name)
	require.Contains(t, elem.Info.Tags, chaos.NetworkChaosTag)
}

// TestNewPartitionGenerator_StrategySelection tests strategy selection based on config.
func TestNewPartitionGenerator_StrategySelection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		config       *Config
		wantErr      bool
		strategyName string
	}{
		{
			name: "selects label strategy when LabelConfig set",
			config: &Config{
				LabelConfig: &LabelStrategyConfig{
					LabelKey:       "tier",
					ExplicitGroups: [][]string{{"frontend"}},
				},
			},
			strategyName: "label-partition",
		},
		{
			name: "selects podname strategy when PodNameConfig set",
			config: &Config{
				PodNameConfig: &PodNameStrategyConfig{
					ExplicitGroups: [][]string{{"pod-a"}},
				},
			},
			strategyName: "pod-name-partition",
		},
		{
			name: "error when both configs set",
			config: &Config{
				LabelConfig: &LabelStrategyConfig{
					LabelKey:       "tier",
					ExplicitGroups: [][]string{{"frontend"}},
				},
				PodNameConfig: &PodNameStrategyConfig{
					ExplicitGroups: [][]string{{"pod-a"}},
				},
			},
			wantErr: true,
		},
		{
			name:    "error when neither config set",
			config:  &Config{},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gen, err := newTestGenerator(tt.config)

			if tt.wantErr {
				require.Error(t, err)
				require.Nil(t, gen)
			} else {
				require.NoError(t, err)
				require.NotNil(t, gen)
				require.Equal(t, tt.strategyName, gen.strategy.GetName())
			}
		})
	}
}

// TestNewPartitionGenerator_Defaults tests default value application.
func TestNewPartitionGenerator_Defaults(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name              string
		config            *Config
		expectedPrefix    string
		expectedDirection v1alpha1.Direction
	}{
		{
			name: "label strategy applies default prefix",
			config: &Config{
				LabelConfig: &LabelStrategyConfig{
					LabelKey:       "tier",
					ExplicitGroups: [][]string{{"frontend"}},
				},
			},
			expectedPrefix:    "label-partition",
			expectedDirection: v1alpha1.Both,
		},
		{
			name: "podname strategy applies default prefix",
			config: &Config{
				PodNameConfig: &PodNameStrategyConfig{
					ExplicitGroups: [][]string{{"pod-a"}},
				},
			},
			expectedPrefix:    "pod-partition",
			expectedDirection: v1alpha1.Both,
		},
		{
			name: "custom prefix preserved",
			config: &Config{
				Name: "custom-partition",
				LabelConfig: &LabelStrategyConfig{
					LabelKey:       "tier",
					ExplicitGroups: [][]string{{"frontend"}},
				},
			},
			expectedPrefix:    "custom-partition",
			expectedDirection: v1alpha1.Both,
		},
		{
			name: "custom direction preserved",
			config: &Config{
				Direction: v1alpha1.To,
				LabelConfig: &LabelStrategyConfig{
					LabelKey:       "tier",
					ExplicitGroups: [][]string{{"frontend"}},
				},
			},
			expectedPrefix:    "label-partition",
			expectedDirection: v1alpha1.To,
		},
		{
			name: "both custom values preserved",
			config: &Config{
				Name:      "my-workflow",
				Direction: v1alpha1.From,
				PodNameConfig: &PodNameStrategyConfig{
					ExplicitGroups: [][]string{{"pod-a"}},
				},
			},
			expectedPrefix:    "my-workflow",
			expectedDirection: v1alpha1.From,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gen, err := newTestGenerator(tt.config)

			require.NoError(t, err)
			require.NotNil(t, gen)
			require.Equal(t, tt.expectedPrefix, gen.config.Name)
			require.Equal(t, tt.expectedDirection, gen.config.Direction)
		})
	}
}

// TestNewPartitionGenerator_ConfigValidation tests that invalid configs are rejected.
func TestNewPartitionGenerator_ConfigValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		config  *Config
		wantErr string
	}{
		{
			name: "invalid label config - missing label key",
			config: &Config{
				LabelConfig: &LabelStrategyConfig{
					LabelKey:       "",
					ExplicitGroups: [][]string{{"value"}},
				},
			},
			wantErr: "invalid partition config",
		},
		{
			name: "invalid podname config - neither explicit nor num",
			config: &Config{
				PodNameConfig: &PodNameStrategyConfig{},
			},
			wantErr: "invalid partition config",
		},
		{
			name: "invalid label config - both explicit and num",
			config: &Config{
				LabelConfig: &LabelStrategyConfig{
					LabelKey:       "tier",
					ExplicitGroups: [][]string{{"frontend"}},
					NumPartitions: func() *value.Value[uint] {
						v := value.NewValue[uint](2)
						return &v
					}(),
				},
			},
			wantErr: "invalid partition config",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gen, err := newTestGenerator(tt.config)

			require.Error(t, err)
			require.Nil(t, gen)
			require.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

// TestPartitionGenerator_ExplicitGroups tests explicit group generation.
func TestPartitionGenerator_ExplicitGroups(t *testing.T) {
	t.Parallel()

	t.Run("label strategy - validates label values exist", func(t *testing.T) {
		pods := []*corev1.Pod{
			fake.CreateTestPod("pod-a", "test-ns",
				fake.WithLabels(map[string]string{"tier": "frontend"})),
			fake.CreateTestPod("pod-b", "test-ns",
				fake.WithLabels(map[string]string{"tier": "backend"})),
		}

		config := &Config{
			LabelConfig: &LabelStrategyConfig{
				LabelKey:       "tier",
				ExplicitGroups: [][]string{{"frontend"}, {"backend"}},
			},
		}

		gen, err := newTestGenerator(config)
		require.NoError(t, err)

		rt := fake.NewRuntime("test-ns", fake.WithPods(pods...))
		result, err := gen.generateExplicitGroups(context.Background(), rt) //nolint:errcheck

		require.NoError(t, err)
		require.Len(t, result, 2)
		require.Equal(t, []string{"frontend"}, result[0])
		require.Equal(t, []string{"backend"}, result[1])
	})

	t.Run("label strategy - error on missing label value", func(t *testing.T) {
		pods := []*corev1.Pod{
			fake.CreateTestPod("pod-a", "test-ns",
				fake.WithLabels(map[string]string{"tier": "frontend"})),
		}

		config := &Config{
			LabelConfig: &LabelStrategyConfig{
				LabelKey:       "tier",
				ExplicitGroups: [][]string{{"frontend"}, {"nonexistent"}},
			},
		}

		gen, err := newTestGenerator(config)
		require.NoError(t, err)

		rt := fake.NewRuntime("test-ns", fake.WithPods(pods...))
		result, err := gen.generateExplicitGroups(context.Background(), rt) //nolint:errcheck

		require.Error(t, err)
		require.Nil(t, result)
		require.Contains(t, err.Error(), "validation failed")
	})

	t.Run("podname strategy - validates pod names exist", func(t *testing.T) {
		pods := []*corev1.Pod{
			fake.CreateTestPod("pod-a", "test-ns"),
			fake.CreateTestPod("pod-b", "test-ns"),
			fake.CreateTestPod("pod-c", "test-ns"),
		}

		config := &Config{
			PodNameConfig: &PodNameStrategyConfig{
				ExplicitGroups: [][]string{{"pod-a", "pod-b"}, {"pod-c"}},
			},
		}

		gen, err := newTestGenerator(config)
		require.NoError(t, err)

		rt := fake.NewRuntime("test-ns", fake.WithPods(pods...))
		result, err := gen.generateExplicitGroups(context.Background(), rt)

		require.NoError(t, err)
		require.Len(t, result, 2)
		require.Equal(t, []string{"pod-a", "pod-b"}, result[0])
		require.Equal(t, []string{"pod-c"}, result[1])
	})

	t.Run("podname strategy - error on missing pod", func(t *testing.T) {
		pods := []*corev1.Pod{
			fake.CreateTestPod("pod-a", "test-ns"),
		}

		config := &Config{
			PodNameConfig: &PodNameStrategyConfig{
				ExplicitGroups: [][]string{{"pod-a"}, {"pod-nonexistent"}},
			},
		}

		gen, err := newTestGenerator(config)
		require.NoError(t, err)

		rt := fake.NewRuntime("test-ns", fake.WithPods(pods...))
		result, err := gen.generateExplicitGroups(context.Background(), rt) //nolint:errcheck

		require.Error(t, err)
		require.Nil(t, result)
		require.Contains(t, err.Error(), "validation failed")
	})
}

// TestPartitionGenerator_RandomGroups tests random group generation.
func TestPartitionGenerator_RandomGroups(t *testing.T) {
	t.Parallel()

	t.Run("label strategy - distributes all label values", func(t *testing.T) {
		pods := []*corev1.Pod{
			fake.CreateTestPod("pod-a", "test-ns",
				fake.WithLabels(map[string]string{"tier": "frontend"})),
			fake.CreateTestPod("pod-b", "test-ns",
				fake.WithLabels(map[string]string{"tier": "backend"})),
			fake.CreateTestPod("pod-c", "test-ns",
				fake.WithLabels(map[string]string{"tier": "database"})),
			fake.CreateTestPod("pod-d", "test-ns",
				fake.WithLabels(map[string]string{"tier": "cache"})),
		}

		numParts := value.NewValue[uint](2)
		config := &Config{
			LabelConfig: &LabelStrategyConfig{
				LabelKey:      "tier",
				NumPartitions: &numParts,
			},
		}

		gen, err := newTestGenerator(config)
		require.NoError(t, err)

		rt := fake.NewRuntime("test-ns", fake.WithPods(pods...))
		result, err := gen.generateRandomGroups(context.Background(), rt)

		require.NoError(t, err)
		require.Len(t, result, 2)

		// Verify all label values are distributed
		allValues := make(map[string]bool)
		for _, group := range result {
			for _, val := range group {
				allValues[val] = true
			}
		}
		require.Len(t, allValues, 4)
	})

	t.Run("label strategy - uses target labels when specified", func(t *testing.T) {
		pods := []*corev1.Pod{
			fake.CreateTestPod("pod-a", "test-ns",
				fake.WithLabels(map[string]string{"tier": "frontend"})),
			fake.CreateTestPod("pod-b", "test-ns",
				fake.WithLabels(map[string]string{"tier": "backend"})),
			fake.CreateTestPod("pod-c", "test-ns",
				fake.WithLabels(map[string]string{"tier": "database"})),
		}

		numParts := value.NewValue[uint](2)
		config := &Config{
			LabelConfig: &LabelStrategyConfig{
				LabelKey:      "tier",
				TargetLabels:  []string{"frontend", "backend"},
				NumPartitions: &numParts,
			},
		}

		gen, err := newTestGenerator(config)
		require.NoError(t, err)

		rt := fake.NewRuntime("test-ns", fake.WithPods(pods...))
		result, err := gen.generateRandomGroups(context.Background(), rt)

		require.NoError(t, err)
		require.Len(t, result, 2)

		// Verify only target labels are distributed
		allValues := make(map[string]bool)
		for _, group := range result {
			for _, val := range group {
				allValues[val] = true
			}
		}
		require.Len(t, allValues, 2)
		require.True(t, allValues["frontend"])
		require.True(t, allValues["backend"])
		require.False(t, allValues["database"])
	})

	t.Run("podname strategy - distributes all pods", func(t *testing.T) {
		pods := []*corev1.Pod{
			fake.CreateTestPod("pod-a", "test-ns"),
			fake.CreateTestPod("pod-b", "test-ns"),
			fake.CreateTestPod("pod-c", "test-ns"),
			fake.CreateTestPod("pod-d", "test-ns"),
		}

		numParts := value.NewValue[uint](2)
		config := &Config{
			PodNameConfig: &PodNameStrategyConfig{
				NumPartitions: &numParts,
			},
		}

		gen, err := newTestGenerator(config)
		require.NoError(t, err)

		rt := fake.NewRuntime("test-ns", fake.WithPods(pods...))
		result, err := gen.generateRandomGroups(context.Background(), rt)

		require.NoError(t, err)
		require.Len(t, result, 2)

		// Verify all pods are distributed
		allPods := make(map[string]bool)
		for _, group := range result {
			for _, pod := range group {
				allPods[pod] = true
			}
		}
		require.Len(t, allPods, 4)
	})

	t.Run("podname strategy - uses target pods when specified", func(t *testing.T) {
		pods := []*corev1.Pod{
			fake.CreateTestPod("pod-a", "test-ns"),
			fake.CreateTestPod("pod-b", "test-ns"),
			fake.CreateTestPod("pod-c", "test-ns"),
		}

		numParts := value.NewValue[uint](2)
		config := &Config{
			PodNameConfig: &PodNameStrategyConfig{
				TargetPods:    []string{"pod-a", "pod-b"},
				NumPartitions: &numParts,
			},
		}

		gen, err := newTestGenerator(config)
		require.NoError(t, err)

		rt := fake.NewRuntime("test-ns", fake.WithPods(pods...))
		result, err := gen.generateRandomGroups(context.Background(), rt)

		require.NoError(t, err)
		require.Len(t, result, 2)

		// Verify only target pods are distributed
		allPods := make(map[string]bool)
		for _, group := range result {
			for _, pod := range group {
				allPods[pod] = true
			}
		}
		require.Len(t, allPods, 2)
		require.True(t, allPods["pod-a"])
		require.True(t, allPods["pod-b"])
		require.False(t, allPods["pod-c"])
	})

	t.Run("error - not enough entities for partitions", func(t *testing.T) {
		pods := []*corev1.Pod{
			fake.CreateTestPod("pod-a", "test-ns"),
		}

		numParts := value.NewValue[uint](3)
		config := &Config{
			PodNameConfig: &PodNameStrategyConfig{
				NumPartitions: &numParts,
			},
		}

		gen, err := newTestGenerator(config)
		require.NoError(t, err)

		rt := fake.NewRuntime("test-ns", fake.WithPods(pods...))
		result, err := gen.generateRandomGroups(context.Background(), rt)

		require.Error(t, err)
		require.Nil(t, result)
		require.Contains(t, err.Error(), "not enough entities")
	})
}
