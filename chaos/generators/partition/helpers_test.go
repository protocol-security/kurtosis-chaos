package partition

import (
	"testing"
	"time"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/protocol-security/kurtosis-chaos/value"
)

func TestLabelStrategy_ComputeSelectiveAccessSpecs(t *testing.T) {
	testDuration := value.NewDuration(60 * time.Second)

	tests := []struct {
		name        string
		labelKey    string
		labelGroups [][]string
		rules       []SelectiveAccessRule
		direction   v1alpha1.Direction
		duration    *value.Duration
		wantSpecs   int
		wantErr     bool
		errContains string
	}{
		{
			name:     "single rule blocks one group",
			labelKey: "tier",
			labelGroups: [][]string{
				{"frontend", "api"},
				{"backend", "worker"},
				{"database"},
			},
			rules: []SelectiveAccessRule{
				{
					PodName:             "observer",
					AllowedGroupIndices: []uint{0, 2},
				},
			},
			direction: v1alpha1.Both,
			duration:  &testDuration,
			wantSpecs: 1, // Blocks group 1 only
			wantErr:   false,
		},
		{
			name:     "single rule blocks multiple groups",
			labelKey: "role",
			labelGroups: [][]string{
				{"primary"},
				{"secondary"},
				{"tertiary"},
				{"backup"},
			},
			rules: []SelectiveAccessRule{
				{
					PodName:             "restricted-pod",
					AllowedGroupIndices: []uint{0},
				},
			},
			direction: v1alpha1.Both,
			wantSpecs: 3, // Blocks groups 1, 2, 3
			wantErr:   false,
		},
		{
			name:     "multiple rules create multiple blocking specs",
			labelKey: "service-type",
			labelGroups: [][]string{
				{"cache"},
				{"queue"},
				{"storage"},
			},
			rules: []SelectiveAccessRule{
				{
					PodName:             "pod-a",
					AllowedGroupIndices: []uint{0},
				},
				{
					PodName:             "pod-b",
					AllowedGroupIndices: []uint{1},
				},
			},
			direction: v1alpha1.Both,
			wantSpecs: 4, // pod-a blocks 2 groups, pod-b blocks 2 groups
			wantErr:   false,
		},
		{
			name:     "rule allowing all groups creates no specs",
			labelKey: "tier",
			labelGroups: [][]string{
				{"frontend"},
				{"backend"},
			},
			rules: []SelectiveAccessRule{
				{
					PodName:             "admin",
					AllowedGroupIndices: []uint{0, 1},
				},
			},
			direction: v1alpha1.Both,
			wantSpecs: 0, // No blocking needed
			wantErr:   false,
		},
		{
			name:     "empty label values in group are skipped",
			labelKey: "tier",
			labelGroups: [][]string{
				{"frontend"},
				{}, // empty group
				{"backend"},
			},
			rules: []SelectiveAccessRule{
				{
					PodName:             "observer",
					AllowedGroupIndices: []uint{0},
				},
			},
			direction: v1alpha1.Both,
			wantSpecs: 1, // Only blocks group 2 (group 1 is empty)
			wantErr:   false,
		},
		{
			name:        "empty rules returns empty specs",
			labelKey:    "tier",
			labelGroups: [][]string{{"a"}, {"b"}},
			rules:       []SelectiveAccessRule{},
			direction:   v1alpha1.Both,
			wantSpecs:   0,
			wantErr:     false,
		},
		{
			name:        "nil rules returns empty specs",
			labelKey:    "tier",
			labelGroups: [][]string{{"a"}, {"b"}},
			rules:       nil,
			direction:   v1alpha1.Both,
			wantSpecs:   0,
			wantErr:     false,
		},
		{
			name:     "invalid group index returns error",
			labelKey: "tier",
			labelGroups: [][]string{
				{"a"},
				{"b"},
			},
			rules: []SelectiveAccessRule{
				{
					PodName:             "test",
					AllowedGroupIndices: []uint{5}, // Invalid - only 2 groups
				},
			},
			direction:   v1alpha1.Both,
			wantErr:     true,
			errContains: "exceeds max index",
		},
		{
			name:     "group index exactly at boundary returns error",
			labelKey: "tier",
			labelGroups: [][]string{
				{"a"},
				{"b"},
			},
			rules: []SelectiveAccessRule{
				{
					PodName:             "test",
					AllowedGroupIndices: []uint{2}, // Invalid - max index is 1
				},
			},
			direction:   v1alpha1.Both,
			wantErr:     true,
			errContains: "exceeds max index 1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			strategy := NewLabelStrategy(tt.labelKey)
			specs, err := strategy.ComputeSelectiveAccessSpecs(
				tt.labelGroups,
				tt.rules,
				tt.direction,
				tt.duration,
			)

			if tt.wantErr {
				require.Error(t, err)
				if tt.errContains != "" {
					require.Contains(t, err.Error(), tt.errContains)
				}
				return
			}

			require.NoError(t, err)
			require.Len(t, specs, tt.wantSpecs)

			// validate spec structure
			for i, spec := range specs {
				require.NoError(t, spec.Validate(), "spec %d should be valid", i)

				// Verify impact selector uses pod names
				require.NotNil(t, spec.Impact)

				// Verify target selector uses label expressions
				require.NotNil(t, spec.Target)

				// Verify direction
				require.Equal(t, tt.direction, spec.Direction)

				// Verify duration if specified
				if tt.duration != nil {
					require.NotNil(t, spec.Duration)
					require.Equal(t, *tt.duration, *spec.Duration)
				}
			}
		})
	}
}

func TestValidateSelectiveAccessRules(t *testing.T) {
	tests := []struct {
		name        string
		rules       []SelectiveAccessRule
		numGroups   int
		wantErr     bool
		errContains string
	}{
		{
			name: "valid rules pass validation",
			rules: []SelectiveAccessRule{
				{PodName: "pod-a", AllowedGroupIndices: []uint{0, 1}},
				{PodName: "pod-b", AllowedGroupIndices: []uint{2}},
			},
			numGroups: 3,
			wantErr:   false,
		},
		{
			name: "index equals numGroups fails",
			rules: []SelectiveAccessRule{
				{PodName: "pod-a", AllowedGroupIndices: []uint{3}},
			},
			numGroups:   3,
			wantErr:     true,
			errContains: "exceeds max index 2",
		},
		{
			name: "index greater than numGroups fails",
			rules: []SelectiveAccessRule{
				{PodName: "pod-a", AllowedGroupIndices: []uint{10}},
			},
			numGroups:   3,
			wantErr:     true,
			errContains: "exceeds max index",
		},
		{
			name: "multiple rules with one invalid index fails",
			rules: []SelectiveAccessRule{
				{PodName: "pod-a", AllowedGroupIndices: []uint{0}},
				{PodName: "pod-b", AllowedGroupIndices: []uint{5}},
			},
			numGroups:   2,
			wantErr:     true,
			errContains: "exceeds max index",
		},
		{
			name:      "empty rules pass validation",
			rules:     []SelectiveAccessRule{},
			numGroups: 3,
			wantErr:   false,
		},
		{
			name:      "nil rules pass validation",
			rules:     nil,
			numGroups: 3,
			wantErr:   false,
		},
		{
			name: "zero groups with rules fails",
			rules: []SelectiveAccessRule{
				{PodName: "pod-a", AllowedGroupIndices: []uint{0}},
			},
			numGroups:   0,
			wantErr:     true,
			errContains: "exceeds max index",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateSelectiveAccessRules(tt.rules, tt.numGroups)

			if tt.wantErr {
				require.Error(t, err)
				if tt.errContains != "" {
					require.Contains(t, err.Error(), tt.errContains)
				}
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestPodNameStrategy_ComputeSelectiveAccessSpecs(t *testing.T) {
	strategy := NewPodNameStrategy()
	duration := value.NewDuration(5 * time.Minute)

	t.Run("basic selective access - observer can access groups 0 and 2", func(t *testing.T) {
		groups := [][]string{
			{"pod-0", "pod-1"},
			{"pod-2", "pod-3"},
			{"pod-4", "pod-5"},
		}

		rules := []SelectiveAccessRule{
			{
				PodName:             "observer",
				AllowedGroupIndices: []uint{0, 2},
			},
		}

		specs, err := strategy.ComputeSelectiveAccessSpecs(
			groups,
			rules,
			v1alpha1.Both,
			&duration,
		)

		require.NoError(t, err)
		assert.Len(t, specs, 1, "should create 1 spec blocking group 1")

		spec := specs[0]
		assert.Equal(t, v1alpha1.Both, spec.Direction)
		assert.Equal(t, &duration, spec.Duration)

		assert.ElementsMatch(t, []string{"observer"}, spec.Impact.PodNames)
		assert.ElementsMatch(t, []string{"pod-2", "pod-3"}, spec.Target.PodNames)
	})

	t.Run("multiple observers with different access", func(t *testing.T) {
		groups := [][]string{
			{"pod-0"},
			{"pod-1"},
			{"pod-2"},
		}

		rules := []SelectiveAccessRule{
			{
				PodName:             "observer-1",
				AllowedGroupIndices: []uint{0},
			},
			{
				PodName:             "observer-2",
				AllowedGroupIndices: []uint{1, 2},
			},
		}

		specs, err := strategy.ComputeSelectiveAccessSpecs(
			groups,
			rules,
			v1alpha1.To,
			nil,
		)

		require.NoError(t, err)
		assert.Len(t, specs, 3, "observer-1 blocks 2 groups, observer-2 blocks 1 group")

		for _, spec := range specs {
			assert.Equal(t, v1alpha1.To, spec.Direction)
			assert.Nil(t, spec.Duration)
		}

		observer1Specs := 0
		observer2Specs := 0
		for _, spec := range specs {
			if spec.Impact.PodNames[0] == "observer-1" {
				observer1Specs++
			}
			if spec.Impact.PodNames[0] == "observer-2" {
				observer2Specs++
			}
		}
		assert.Equal(t, 2, observer1Specs, "observer-1 should block groups 1 and 2")
		assert.Equal(t, 1, observer2Specs, "observer-2 should block group 0")
	})

	t.Run("empty rules returns empty specs", func(t *testing.T) {
		groups := [][]string{{"pod-0"}, {"pod-1"}}
		rules := []SelectiveAccessRule{}

		specs, err := strategy.ComputeSelectiveAccessSpecs(
			groups,
			rules,
			v1alpha1.Both,
			nil,
		)

		require.NoError(t, err)
		assert.Empty(t, specs)
	})

	t.Run("observer with access to all groups creates no specs", func(t *testing.T) {
		groups := [][]string{{"pod-0"}, {"pod-1"}, {"pod-2"}}
		rules := []SelectiveAccessRule{
			{
				PodName:             "full-observer",
				AllowedGroupIndices: []uint{0, 1, 2},
			},
		}

		specs, err := strategy.ComputeSelectiveAccessSpecs(
			groups,
			rules,
			v1alpha1.Both,
			nil,
		)

		require.NoError(t, err)
		assert.Empty(t, specs, "observer with full access shouldn't create blocking specs")
	})

	t.Run("skip empty groups", func(t *testing.T) {
		groups := [][]string{
			{"pod-0"},
			{},
			{"pod-2"},
		}

		rules := []SelectiveAccessRule{
			{
				PodName:             "observer",
				AllowedGroupIndices: []uint{0},
			},
		}

		specs, err := strategy.ComputeSelectiveAccessSpecs(
			groups,
			rules,
			v1alpha1.Both,
			nil,
		)

		require.NoError(t, err)
		assert.Len(t, specs, 1, "should create 1 spec, skipping empty group 1")
		assert.ElementsMatch(t, []string{"pod-2"}, specs[0].Target.PodNames)
	})

	t.Run("group index out of range returns error", func(t *testing.T) {
		groups := [][]string{{"pod-0"}, {"pod-1"}}
		rules := []SelectiveAccessRule{
			{
				PodName:             "observer",
				AllowedGroupIndices: []uint{0, 5},
			},
		}

		_, err := strategy.ComputeSelectiveAccessSpecs(
			groups,
			rules,
			v1alpha1.Both,
			nil,
		)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "group index 5 exceeds max index 1")
	})
}

func TestPodNameStrategy_ValidateSelectivePodsNotInGroups(t *testing.T) {
	strategy := &podNameStrategy{}

	t.Run("valid - selective pod not in any group", func(t *testing.T) {
		groups := [][]string{
			{"pod-0", "pod-1"},
			{"pod-2", "pod-3"},
		}

		rules := []SelectiveAccessRule{
			{
				PodName:             "observer",
				AllowedGroupIndices: []uint{0},
			},
		}

		err := strategy.validateSelectivePodsNotInGroups(rules, groups)
		assert.NoError(t, err)
	})

	t.Run("error - selective pod in group 0", func(t *testing.T) {
		groups := [][]string{
			{"pod-0", "observer"},
			{"pod-2", "pod-3"},
		}

		rules := []SelectiveAccessRule{
			{
				PodName:             "observer",
				AllowedGroupIndices: []uint{1},
			},
		}

		err := strategy.validateSelectivePodsNotInGroups(rules, groups)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "selective access pod \"observer\" cannot be in partition groups")
	})

	t.Run("error - selective pod in group 1", func(t *testing.T) {
		groups := [][]string{
			{"pod-0", "pod-1"},
			{"metrics-collector", "pod-3"},
		}

		rules := []SelectiveAccessRule{
			{
				PodName:             "metrics-collector",
				AllowedGroupIndices: []uint{0},
			},
		}

		err := strategy.validateSelectivePodsNotInGroups(rules, groups)
		require.Error(t, err)
		assert.Contains(t, err.Error(),
			"selective access pod \"metrics-collector\" cannot be in partition groups")
	})

	t.Run("multiple selective pods - one invalid", func(t *testing.T) {
		groups := [][]string{
			{"pod-0", "bad-observer"},
			{"pod-2"},
		}

		rules := []SelectiveAccessRule{
			{
				PodName:             "good-observer",
				AllowedGroupIndices: []uint{0},
			},
			{
				PodName:             "bad-observer",
				AllowedGroupIndices: []uint{1},
			},
		}

		err := strategy.validateSelectivePodsNotInGroups(rules, groups)
		require.Error(t, err)
		assert.Contains(t, err.Error(),
			"selective access pod \"bad-observer\" cannot be in partition groups")
	})

	t.Run("empty groups and rules", func(t *testing.T) {
		groups := [][]string{}
		rules := []SelectiveAccessRule{}

		err := strategy.validateSelectivePodsNotInGroups(rules, groups)
		assert.NoError(t, err)
	})

	t.Run("empty groups with rules", func(t *testing.T) {
		groups := [][]string{}
		rules := []SelectiveAccessRule{
			{
				PodName:             "observer",
				AllowedGroupIndices: []uint{},
			},
		}

		err := strategy.validateSelectivePodsNotInGroups(rules, groups)
		assert.NoError(t, err, "no groups means pod can't be in any")
	})
}

func TestLabelStrategy_ComputePartitionSpecs_WithBaseExpressions(t *testing.T) {
	t.Parallel()

	baseExpr := metav1.LabelSelectorRequirement{
		Key:      "env",
		Operator: metav1.LabelSelectorOpIn,
		Values:   []string{"prod"},
	}
	strategy := NewLabelStrategy("tier", WithBaseExpressions(
		[]metav1.LabelSelectorRequirement{baseExpr},
	))
	dur := value.NewDuration(30 * time.Second)

	groups := [][]string{{"frontend", "api"}, {"backend", "worker"}}
	specs, err := strategy.ComputePartitionSpecs(groups, v1alpha1.Both, &dur)

	require.NoError(t, err)
	require.Len(t, specs, 2)

	for _, spec := range specs {
		assert.Contains(t, spec.Impact.Expressions, baseExpr,
			"impact selector should include base expressions")
		assert.Contains(t, spec.Target.Expressions, baseExpr,
			"target selector should include base expressions")
	}
}

func TestLabelStrategy_ComputeSelectiveAccessSpecs_WithBaseExpressions(t *testing.T) {
	t.Parallel()

	baseExpr := metav1.LabelSelectorRequirement{
		Key:      "env",
		Operator: metav1.LabelSelectorOpIn,
		Values:   []string{"prod"},
	}
	strategy := NewLabelStrategy("tier", WithBaseExpressions(
		[]metav1.LabelSelectorRequirement{baseExpr},
	))
	dur := value.NewDuration(30 * time.Second)

	groups := [][]string{{"frontend"}, {"backend"}, {"database"}}
	rules := []SelectiveAccessRule{
		{PodName: "observer", AllowedGroupIndices: []uint{0}},
	}

	specs, err := strategy.ComputeSelectiveAccessSpecs(
		groups, rules, v1alpha1.Both, &dur,
	)

	require.NoError(t, err)
	require.Len(t, specs, 2)

	for _, spec := range specs {
		assert.Len(t, spec.Impact.PodNames, 1,
			"impact should use pod name only")
		assert.Empty(t, spec.Impact.Expressions,
			"impact should not have label expressions")
		assert.Contains(t, spec.Target.Expressions, baseExpr,
			"target selector should include base expressions")
	}
}

func TestLabelStrategy_ComputeSelectiveAccessSpecs_NoStateMutation(t *testing.T) {
	t.Parallel()

	baseExpr := metav1.LabelSelectorRequirement{
		Key:      "env",
		Operator: metav1.LabelSelectorOpIn,
		Values:   []string{"prod"},
	}
	strategy := NewLabelStrategy("tier", WithBaseExpressions(
		[]metav1.LabelSelectorRequirement{baseExpr},
	))

	groups := [][]string{{"frontend"}, {"backend"}}
	rules := []SelectiveAccessRule{
		{PodName: "observer", AllowedGroupIndices: []uint{0}},
	}

	specs1, err := strategy.ComputeSelectiveAccessSpecs(
		groups, rules, v1alpha1.Both, nil,
	)
	require.NoError(t, err)

	specs2, err := strategy.ComputeSelectiveAccessSpecs(
		groups, rules, v1alpha1.Both, nil,
	)
	require.NoError(t, err)

	require.Len(t, specs1, 1)
	require.Len(t, specs2, 1)

	assert.Equal(t, specs1[0].Target.Expressions, specs2[0].Target.Expressions,
		"consecutive calls should produce identical results (no state mutation)")
}
