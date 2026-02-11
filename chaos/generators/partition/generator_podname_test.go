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

// Integration Tests - PodName Strategy End-to-End Workflow Generation

func TestPodNameGenerator_Generate_Integration_Explicit(t *testing.T) {
	t.Parallel()

	pods := []*corev1.Pod{
		fake.CreateTestPod("pod-a", "test-ns"),
		fake.CreateTestPod("pod-b", "test-ns"),
		fake.CreateTestPod("pod-c", "test-ns"),
	}

	duration := value.NewDuration(30 * time.Second)
	config := &Config{
		Name:      "test-partition",
		Duration:  &duration,
		Direction: v1alpha1.Both,
		PodNameConfig: &PodNameStrategyConfig{
			ExplicitGroups: [][]string{{"pod-a", "pod-b"}, {"pod-c"}},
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

func TestPodNameGenerator_Generate_Integration_Random(t *testing.T) {
	t.Parallel()

	pods := []*corev1.Pod{
		fake.CreateTestPod("pod-a", "test-ns"),
		fake.CreateTestPod("pod-b", "test-ns"),
		fake.CreateTestPod("pod-c", "test-ns"),
		fake.CreateTestPod("pod-d", "test-ns"),
	}

	duration := value.NewDuration(30 * time.Second)
	numParts := value.NewValue[uint](2)
	config := &Config{
		Name:      "test-partition",
		Duration:  &duration,
		Direction: v1alpha1.To,
		PodNameConfig: &PodNameStrategyConfig{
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

func TestPodNameGenerator_Generate_Integration_WithFilterOverlaps(t *testing.T) {
	t.Parallel()

	pods := []*corev1.Pod{
		fake.CreateTestPod("pod-a", "test-ns"),
		fake.CreateTestPod("pod-b", "test-ns"),
		fake.CreateTestPod("pod-c", "test-ns"),
	}

	duration := value.NewDuration(30 * time.Second)
	config := &Config{
		Name:           "test-partition",
		Duration:       &duration,
		FilterOverlaps: true,
		PodNameConfig: &PodNameStrategyConfig{
			ExplicitGroups: [][]string{{"pod-a", "pod-b"}, {"pod-b", "pod-c"}},
		},
	}

	gen, err := newTestGenerator(config)
	require.NoError(t, err)

	rt := fake.NewRuntime("test-ns", fake.WithPods(pods...))

	workflow, err := gen.Generate(context.Background(), rt)

	require.NoError(t, err)
	require.NotNil(t, workflow)
}

func TestPodNameGenerator_Generate_Integration_WithSelectiveAccess(t *testing.T) {
	t.Parallel()

	pods := []*corev1.Pod{
		fake.CreateTestPod("pod-a", "test-ns"),
		fake.CreateTestPod("pod-b", "test-ns"),
		fake.CreateTestPod("pod-c", "test-ns"),
		fake.CreateTestPod("observer-pod", "test-ns"),
	}

	duration := value.NewDuration(45 * time.Second)
	config := &Config{
		Name:      "selective-partition",
		Duration:  &duration,
		Direction: v1alpha1.Both,
		PodNameConfig: &PodNameStrategyConfig{
			ExplicitGroups: [][]string{{"pod-a"}, {"pod-b"}, {"pod-c"}},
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

func TestPodNameGenerator_Generate_Integration_MultipleSelectiveRules(t *testing.T) {
	t.Parallel()

	pods := []*corev1.Pod{
		fake.CreateTestPod("pod-a", "test-ns"),
		fake.CreateTestPod("pod-b", "test-ns"),
		fake.CreateTestPod("pod-c", "test-ns"),
		fake.CreateTestPod("monitor-a", "test-ns"),
		fake.CreateTestPod("monitor-b", "test-ns"),
	}

	duration := value.NewDuration(60 * time.Second)
	config := &Config{
		Name:      "multi-selective",
		Duration:  &duration,
		Direction: v1alpha1.Both,
		PodNameConfig: &PodNameStrategyConfig{
			ExplicitGroups: [][]string{{"pod-a"}, {"pod-b"}, {"pod-c"}},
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
