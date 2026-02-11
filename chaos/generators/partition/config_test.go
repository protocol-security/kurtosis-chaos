package partition

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/protocol-security/kurtosis-chaos/value"
)

// TestConfig_Validate tests Config-level validation (strategy selection, duration, etc).
func TestConfig_Validate(t *testing.T) {
	t.Parallel()

	duration := value.NewDuration(30 * time.Second)

	tests := []struct {
		name    string
		config  *Config
		wantErr string
	}{
		{
			name: "valid config with LabelConfig",
			config: &Config{
				LabelConfig: &LabelStrategyConfig{
					LabelKey:       "tier",
					ExplicitGroups: [][]string{{"frontend"}},
				},
			},
		},
		{
			name: "valid config with PodNameConfig",
			config: &Config{
				PodNameConfig: &PodNameStrategyConfig{
					ExplicitGroups: [][]string{{"pod-a"}},
				},
			},
		},
		{
			name: "valid config with duration",
			config: &Config{
				Duration: &duration,
				LabelConfig: &LabelStrategyConfig{
					LabelKey:       "tier",
					ExplicitGroups: [][]string{{"frontend"}},
				},
			},
		},
		{
			name:    "error - neither strategy config",
			config:  &Config{},
			wantErr: "must specify either LabelConfig or PodNameConfig",
		},
		{
			name: "error - both strategy configs",
			config: &Config{
				LabelConfig: &LabelStrategyConfig{
					LabelKey:       "tier",
					ExplicitGroups: [][]string{{"frontend"}},
				},
				PodNameConfig: &PodNameStrategyConfig{
					ExplicitGroups: [][]string{{"pod-a"}},
				},
			},
			wantErr: "cannot specify both LabelConfig and PodNameConfig",
		},
		{
			name: "error - invalid LabelConfig propagates",
			config: &Config{
				LabelConfig: &LabelStrategyConfig{
					LabelKey: "", // Invalid
				},
			},
			wantErr: "invalid LabelConfig",
		},
		{
			name: "error - invalid PodNameConfig propagates",
			config: &Config{
				PodNameConfig: &PodNameStrategyConfig{
					// Neither ExplicitGroups nor NumPartitions
				},
			},
			wantErr: "invalid PodNameConfig",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()

			if tt.wantErr != "" {
				require.Error(t, err)
				require.Contains(t, err.Error(), tt.wantErr)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

// TestLabelStrategyConfig_Validate tests label-specific validation.
func TestLabelStrategyConfig_Validate(t *testing.T) {
	t.Parallel()

	numParts := value.NewValue[uint](2)

	tests := []struct {
		name    string
		config  *LabelStrategyConfig
		wantErr string
	}{
		{
			name: "valid - explicit groups",
			config: &LabelStrategyConfig{
				LabelKey:       "client-type",
				ExplicitGroups: [][]string{{"geth", "besu"}, {"erigon"}},
			},
		},
		{
			name: "valid - num partitions",
			config: &LabelStrategyConfig{
				LabelKey:      "client-type",
				NumPartitions: &numParts,
			},
		},
		{
			name: "valid - num partitions with target labels",
			config: &LabelStrategyConfig{
				LabelKey:      "client-type",
				TargetLabels:  []string{"geth", "besu"},
				NumPartitions: &numParts,
			},
		},
		{
			name: "valid - with selective access rules",
			config: &LabelStrategyConfig{
				LabelKey:       "tier",
				ExplicitGroups: [][]string{{"frontend"}, {"backend"}},
				SelectiveAccessRules: []SelectiveAccessRule{
					{
						PodName:             "observer",
						AllowedGroupIndices: []uint{0},
					},
				},
			},
		},
		{
			name: "error - missing label key",
			config: &LabelStrategyConfig{
				LabelKey:       "",
				ExplicitGroups: [][]string{{"value1"}},
			},
			wantErr: "LabelKey is required",
		},
		{
			name: "error - both explicit groups and num partitions",
			config: &LabelStrategyConfig{
				LabelKey:       "client-type",
				ExplicitGroups: [][]string{{"geth"}},
				NumPartitions:  &numParts,
			},
			wantErr: "cannot specify both",
		},
		{
			name: "error - neither explicit groups nor num partitions",
			config: &LabelStrategyConfig{
				LabelKey: "client-type",
			},
			wantErr: "must specify either",
		},
		{
			name: "error - target labels without num partitions",
			config: &LabelStrategyConfig{
				LabelKey:       "client-type",
				ExplicitGroups: [][]string{{"geth"}},
				TargetLabels:   []string{"geth", "besu"},
			},
			wantErr: "TargetLabels only valid with NumPartitions",
		},
		{
			name: "error - selective access rule with empty pod name",
			config: &LabelStrategyConfig{
				LabelKey:       "tier",
				ExplicitGroups: [][]string{{"frontend"}},
				SelectiveAccessRules: []SelectiveAccessRule{
					{
						PodName:             "",
						AllowedGroupIndices: []uint{0},
					},
				},
			},
			wantErr: "pod-name cannot be empty",
		},
		{
			name: "error - selective access rule with empty indices",
			config: &LabelStrategyConfig{
				LabelKey:       "tier",
				ExplicitGroups: [][]string{{"frontend"}},
				SelectiveAccessRules: []SelectiveAccessRule{
					{
						PodName:             "observer",
						AllowedGroupIndices: []uint{},
					},
				},
			},
			wantErr: "allowed-group-indices cannot be empty",
		},
		{
			name: "error - selective access rule with duplicate indices",
			config: &LabelStrategyConfig{
				LabelKey:       "tier",
				ExplicitGroups: [][]string{{"frontend"}},
				SelectiveAccessRules: []SelectiveAccessRule{
					{
						PodName:             "observer",
						AllowedGroupIndices: []uint{0, 1, 0},
					},
				},
			},
			wantErr: "duplicate group index",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()

			if tt.wantErr != "" {
				require.Error(t, err)
				require.Contains(t, err.Error(), tt.wantErr)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

// TestPodNameStrategyConfig_Validate tests pod-name-specific validation.
func TestPodNameStrategyConfig_Validate(t *testing.T) {
	t.Parallel()

	numParts := value.NewValue[uint](2)

	tests := []struct {
		name    string
		config  *PodNameStrategyConfig
		wantErr string
	}{
		{
			name: "valid - explicit groups",
			config: &PodNameStrategyConfig{
				ExplicitGroups: [][]string{{"pod-a", "pod-b"}, {"pod-c"}},
			},
		},
		{
			name: "valid - num partitions",
			config: &PodNameStrategyConfig{
				NumPartitions: &numParts,
			},
		},
		{
			name: "valid - num partitions with target pods",
			config: &PodNameStrategyConfig{
				TargetPods:    []string{"pod-a", "pod-b"},
				NumPartitions: &numParts,
			},
		},
		{
			name: "valid - with selective access rules",
			config: &PodNameStrategyConfig{
				ExplicitGroups: [][]string{{"pod-a"}, {"pod-b"}},
				SelectiveAccessRules: []SelectiveAccessRule{
					{
						PodName:             "observer",
						AllowedGroupIndices: []uint{0},
					},
				},
			},
		},
		{
			name: "error - both explicit groups and num partitions",
			config: &PodNameStrategyConfig{
				ExplicitGroups: [][]string{{"pod-a"}},
				NumPartitions:  &numParts,
			},
			wantErr: "cannot specify both",
		},
		{
			name:    "error - neither explicit groups nor num partitions",
			config:  &PodNameStrategyConfig{},
			wantErr: "must specify either",
		},
		{
			name: "error - target pods without num partitions",
			config: &PodNameStrategyConfig{
				TargetPods:     []string{"pod-a", "pod-b"},
				ExplicitGroups: [][]string{{"pod-a"}},
			},
			wantErr: "TargetPods only valid with NumPartitions",
		},
		{
			name: "error - selective access rule with empty pod name",
			config: &PodNameStrategyConfig{
				ExplicitGroups: [][]string{{"pod-a"}},
				SelectiveAccessRules: []SelectiveAccessRule{
					{
						PodName:             "",
						AllowedGroupIndices: []uint{0},
					},
				},
			},
			wantErr: "pod-name cannot be empty",
		},
		{
			name: "error - selective access rule with empty indices",
			config: &PodNameStrategyConfig{
				ExplicitGroups: [][]string{{"pod-a"}},
				SelectiveAccessRules: []SelectiveAccessRule{
					{
						PodName:             "observer",
						AllowedGroupIndices: []uint{},
					},
				},
			},
			wantErr: "allowed-group-indices cannot be empty",
		},
		{
			name: "error - selective access rule with duplicate indices",
			config: &PodNameStrategyConfig{
				ExplicitGroups: [][]string{{"pod-a"}},
				SelectiveAccessRules: []SelectiveAccessRule{
					{
						PodName:             "observer",
						AllowedGroupIndices: []uint{0, 1, 0},
					},
				},
			},
			wantErr: "duplicate group index",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()

			if tt.wantErr != "" {
				require.Error(t, err)
				require.Contains(t, err.Error(), tt.wantErr)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

// TestSelectiveAccessRule_Validation tests the shared validation helper.
func TestSelectiveAccessRule_Validation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		rules        []SelectiveAccessRule
		configPrefix string
		wantErr      string
	}{
		{
			name: "valid rules",
			rules: []SelectiveAccessRule{
				{
					PodName:             "observer-1",
					AllowedGroupIndices: []uint{0, 1},
				},
				{
					PodName:             "observer-2",
					AllowedGroupIndices: []uint{2},
				},
			},
			configPrefix: "TestConfig",
		},
		{
			name:         "valid empty rules",
			rules:        []SelectiveAccessRule{},
			configPrefix: "TestConfig",
		},
		{
			name:         "valid nil rules",
			rules:        nil,
			configPrefix: "TestConfig",
		},
		{
			name: "error - empty pod name",
			rules: []SelectiveAccessRule{
				{
					PodName:             "",
					AllowedGroupIndices: []uint{0},
				},
			},
			configPrefix: "LabelConfig",
			wantErr:      "LabelConfig.SelectiveAccessRules[0]: pod-name cannot be empty",
		},
		{
			name: "error - empty allowed indices",
			rules: []SelectiveAccessRule{
				{
					PodName:             "observer",
					AllowedGroupIndices: []uint{},
				},
			},
			configPrefix: "PodNameConfig",
			wantErr:      "PodNameConfig.SelectiveAccessRules[0]: allowed-group-indices cannot be empty",
		},
		{
			name: "error - duplicate indices",
			rules: []SelectiveAccessRule{
				{
					PodName:             "observer",
					AllowedGroupIndices: []uint{0, 1, 2, 1},
				},
			},
			configPrefix: "LabelConfig",
			wantErr:      "LabelConfig.SelectiveAccessRules[0]: duplicate group index 1",
		},
		{
			name: "error - multiple rules, second invalid",
			rules: []SelectiveAccessRule{
				{
					PodName:             "valid-observer",
					AllowedGroupIndices: []uint{0},
				},
				{
					PodName:             "",
					AllowedGroupIndices: []uint{1},
				},
			},
			configPrefix: "TestConfig",
			wantErr:      "TestConfig.SelectiveAccessRules[1]: pod-name cannot be empty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateSelectiveAccessRulesConfig(tt.rules, tt.configPrefix)

			if tt.wantErr != "" {
				require.Error(t, err)
				require.Equal(t, tt.wantErr, err.Error())
			} else {
				require.NoError(t, err)
			}
		})
	}
}
