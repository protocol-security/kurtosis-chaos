package partition

import (
	"context"
	"testing"
	"time"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"

	"github.com/protocol-security/kurtosis-chaos/runtime/fake"
	"github.com/protocol-security/kurtosis-chaos/value"
)

// Integration Tests - Label Strategy End-to-End Workflow Generation

func TestLabelGenerator_Generate_Integration_Explicit(t *testing.T) {
	t.Parallel()

	pods := []*corev1.Pod{
		fake.CreateTestPod("pod-a", "test-ns",
			fake.WithLabels(map[string]string{"client-type": "geth"})),
		fake.CreateTestPod("pod-b", "test-ns",
			fake.WithLabels(map[string]string{"client-type": "besu"})),
		fake.CreateTestPod("pod-c", "test-ns",
			fake.WithLabels(map[string]string{"client-type": "erigon"})),
	}

	duration := value.NewDuration(30 * time.Second)
	config := &Config{
		Name: "test-partition",

		Duration:  &duration,
		Direction: v1alpha1.Both,
		LabelConfig: &LabelStrategyConfig{
			ExplicitGroups: [][]string{{"geth", "besu"}, {"erigon"}},
			LabelKey:       "client-type",
		},
	}

	gen, err := newTestGenerator(config)
	require.NoError(t, err)

	rt := fake.NewRuntime("test-ns", fake.WithPods(pods...))

	workflow, err := gen.Generate(context.Background(), rt)

	require.NoError(t, err)
	require.NotNil(t, workflow)
	require.Contains(t, workflow.Name, "test-partition")
	require.Equal(t, "test-ns", workflow.Namespace)
	require.Equal(t, v1alpha1.TypeParallel, workflow.Spec.Templates[0].Type)
	require.NotEmpty(t, workflow.Spec.Templates[0].Children)
}

func TestLabelGenerator_Generate_Integration_Random(t *testing.T) {
	t.Parallel()

	pods := []*corev1.Pod{
		fake.CreateTestPod("pod-a", "test-ns",
			fake.WithLabels(map[string]string{"client-type": "geth"})),
		fake.CreateTestPod("pod-b", "test-ns",
			fake.WithLabels(map[string]string{"client-type": "besu"})),
		fake.CreateTestPod("pod-c", "test-ns",
			fake.WithLabels(map[string]string{"client-type": "erigon"})),
		fake.CreateTestPod("pod-d", "test-ns",
			fake.WithLabels(map[string]string{"client-type": "nethermind"})),
	}

	duration := value.NewDuration(30 * time.Second)
	numParts := value.NewValue[uint](2)
	config := &Config{
		Name:      "test-partition",
		Duration:  &duration,
		Direction: v1alpha1.To,
		LabelConfig: &LabelStrategyConfig{
			LabelKey:      "client-type",
			NumPartitions: &numParts,
		},
	}

	gen, err := newTestGenerator(config)
	require.NoError(t, err)

	rt := fake.NewRuntime("test-ns", fake.WithPods(pods...))

	workflow, err := gen.Generate(context.Background(), rt)

	require.NoError(t, err)
	require.NotNil(t, workflow)
	require.Contains(t, workflow.Name, "test-partition")
	require.Equal(t, "test-ns", workflow.Namespace)
	require.Equal(t, v1alpha1.TypeParallel, workflow.Spec.Templates[0].Type)
	require.NotEmpty(t, workflow.Spec.Templates[0].Children)
}

func TestLabelGenerator_Generate_Integration_WithFilterOverlaps(t *testing.T) {
	t.Parallel()

	pods := []*corev1.Pod{
		fake.CreateTestPod("pod-a", "test-ns",
			fake.WithLabels(map[string]string{"client-type": "geth"})),
		fake.CreateTestPod("pod-b", "test-ns",
			fake.WithLabels(map[string]string{"client-type": "besu"})),
		fake.CreateTestPod("pod-c", "test-ns",
			fake.WithLabels(map[string]string{"client-type": "erigon"})),
	}

	duration := value.NewDuration(30 * time.Second)
	config := &Config{
		Name: "test-partition",

		Duration:       &duration,
		FilterOverlaps: true,
		LabelConfig: &LabelStrategyConfig{
			LabelKey:       "client-type",
			ExplicitGroups: [][]string{{"geth", "besu"}, {"besu", "erigon"}},
		},
	}

	gen, err := newTestGenerator(config)
	require.NoError(t, err)

	rt := fake.NewRuntime("test-ns", fake.WithPods(pods...))

	workflow, err := gen.Generate(context.Background(), rt)

	require.NoError(t, err)
	require.NotNil(t, workflow)
}

func TestLabelGenerator_Generate_Integration_WithSelectiveAccess(t *testing.T) {
	t.Parallel()

	pods := []*corev1.Pod{
		fake.CreateTestPod("pod-a", "test-ns",
			fake.WithLabels(map[string]string{"tier": "frontend"})),
		fake.CreateTestPod("pod-b", "test-ns",
			fake.WithLabels(map[string]string{"tier": "backend"})),
		fake.CreateTestPod("pod-c", "test-ns",
			fake.WithLabels(map[string]string{"tier": "database"})),
		fake.CreateTestPod("observer-pod", "test-ns",
			fake.WithLabels(map[string]string{"role": "metrics"})),
	}

	duration := value.NewDuration(45 * time.Second)
	config := &Config{
		Name: "selective-partition",

		Duration:  &duration,
		Direction: v1alpha1.Both,
		LabelConfig: &LabelStrategyConfig{
			LabelKey:       "tier",
			ExplicitGroups: [][]string{{"frontend"}, {"backend"}, {"database"}},
			SelectiveAccessRules: []SelectiveAccessRule{
				{
					PodName:             "observer-pod",
					AllowedGroupIndices: []uint{0, 2},
				},
			},
		},
	}

	gen, err := newTestGenerator(config)
	require.NoError(t, err)

	rt := fake.NewRuntime("test-ns", fake.WithPods(pods...))

	workflow, err := gen.Generate(context.Background(), rt)

	require.NoError(t, err)
	require.NotNil(t, workflow)
	require.Contains(t, workflow.Name, "selective-partition")
	require.Equal(t, "test-ns", workflow.Namespace)
	require.NotEmpty(t, workflow.Spec.Templates)
}

func TestLabelGenerator_Generate_Integration_MultipleSelectiveRules(t *testing.T) {
	t.Parallel()

	pods := []*corev1.Pod{
		fake.CreateTestPod("pod-a", "test-ns",
			fake.WithLabels(map[string]string{"service": "cache"})),
		fake.CreateTestPod("pod-b", "test-ns",
			fake.WithLabels(map[string]string{"service": "queue"})),
		fake.CreateTestPod("pod-c", "test-ns",
			fake.WithLabels(map[string]string{"service": "storage"})),
		fake.CreateTestPod("monitor-a", "test-ns",
			fake.WithLabels(map[string]string{"role": "monitoring"})),
		fake.CreateTestPod("monitor-b", "test-ns",
			fake.WithLabels(map[string]string{"role": "monitoring"})),
	}

	duration := value.NewDuration(60 * time.Second)
	config := &Config{
		Name: "multi-selective",

		Duration:  &duration,
		Direction: v1alpha1.Both,
		LabelConfig: &LabelStrategyConfig{
			LabelKey:       "service",
			ExplicitGroups: [][]string{{"cache"}, {"queue"}, {"storage"}},
			SelectiveAccessRules: []SelectiveAccessRule{
				{
					PodName:             "monitor-a",
					AllowedGroupIndices: []uint{0},
				},
				{
					PodName:             "monitor-b",
					AllowedGroupIndices: []uint{1, 2},
				},
			},
		},
	}

	gen, err := newTestGenerator(config)
	require.NoError(t, err)

	rt := fake.NewRuntime("test-ns", fake.WithPods(pods...))

	workflow, err := gen.Generate(context.Background(), rt)

	require.NoError(t, err)
	require.NotNil(t, workflow)
	require.Contains(t, workflow.Name, "multi-selective")
	require.Equal(t, "test-ns", workflow.Namespace)
	require.NotEmpty(t, workflow.Spec.Templates)
}
