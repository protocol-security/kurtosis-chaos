package partition

import (
	"fmt"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/protocol-security/kurtosis-chaos/value"
)

const (
	// GeneratorName is the registry name for the partition generator.
	GeneratorName = "partition"

	generatorDescription = "Generates network partition workflows that isolate groups of pods"
)

// SelectiveAccessRule restricts a specific pod to communicate with only
// a subset of partition groups. All groups not in AllowedGroupIndices
// will be blocked from the specified pod.
//
// Example:
//
//	Rule: {PodName: "metrics-collector", AllowedGroupIndices: [0, 2]}
//	Result: "metrics-collector" can only talk to groups 0 and 2
type SelectiveAccessRule struct {
	// PodName is the exact pod name (metadata.name) to restrict
	PodName string `json:"pod-name"`

	// AllowedGroupIndices specifies which partition groups this pod
	// can communicate with (by zero-based index).
	// All other groups will be blocked.
	AllowedGroupIndices []uint `json:"allowed-group-indices"`
}

// validateSelectiveAccessRulesConfig validates common SelectiveAccessRule fields.
// The configPrefix parameter is used in error messages to identify the config type.
func validateSelectiveAccessRulesConfig(
	rules []SelectiveAccessRule,
	configPrefix string,
) error {
	for i, rule := range rules {
		if rule.PodName == "" {
			return fmt.Errorf("%s.SelectiveAccessRules[%d]: pod-name cannot be empty", configPrefix, i)
		}

		if len(rule.AllowedGroupIndices) == 0 {
			return fmt.Errorf("%s.SelectiveAccessRules[%d]: allowed-group-indices cannot be empty", configPrefix, i)
		}

		seen := make(map[uint]bool)
		for _, idx := range rule.AllowedGroupIndices {
			if seen[idx] {
				return fmt.Errorf("%s.SelectiveAccessRules[%d]: duplicate group index %d", configPrefix, i, idx)
			}
			seen[idx] = true
		}
	}

	return nil
}

// LabelStrategyConfig contains label-specific partition configuration.
type LabelStrategyConfig struct {
	// LabelKey is the label key to partition by (required).
	LabelKey string `json:"label-key"`

	// BaseExpressions are prepended to all selector expressions in generated partitions.
	// This allows filtering partitions to a subset of pods matching additional criteria.
	BaseExpressions []metav1.LabelSelectorRequirement `json:"base-expressions,omitempty"`

	// TargetLabels limits which label values to consider when using NumPartitions.
	// If not specified, all label values found in runtime are used.
	TargetLabels []string `json:"target-labels,omitempty"`

	// ExplicitGroups defines predefined partition groups. Each sub-slice contains label values
	// that form one partition group. Mutually exclusive with NumPartitions.
	ExplicitGroups [][]string `json:"explicit-groups,omitempty"`

	// NumPartitions randomly distributes entities into N partitions
	// (mutually exclusive with ExplicitGroups).
	NumPartitions *value.Value[uint] `json:"num-partitions,omitempty"`

	// SelectiveAccessRules defines pods with restricted access to specific groups.
	// Optional: if empty, no selective access restrictions are applied.
	SelectiveAccessRules []SelectiveAccessRule `json:"selective-access-rules,omitempty"`
}

func (c *LabelStrategyConfig) Validate() error {
	if len(c.TargetLabels) > 0 && c.NumPartitions == nil {
		return fmt.Errorf("LabelConfig.TargetLabels only valid with NumPartitions")
	}

	if c.ExplicitGroups != nil && c.NumPartitions != nil {
		return fmt.Errorf("cannot specify both ExplicitGroups and NumPartitions")
	}

	if c.ExplicitGroups == nil && c.NumPartitions == nil {
		return fmt.Errorf("must specify either ExplicitGroups or NumPartitions")
	}

	if c.LabelKey == "" {
		return fmt.Errorf("LabelConfig.LabelKey is required")
	}

	if err := validateSelectiveAccessRulesConfig(c.SelectiveAccessRules, "LabelConfig"); err != nil {
		return err
	}

	return nil
}

// PodNameStrategyConfig contains pod-name-specific partition configuration.
type PodNameStrategyConfig struct {
	// TargetPods limits which pods to consider when using NumPartitions.
	// If not specified, all pods found in runtime are used.
	TargetPods []string `json:"target-pods,omitempty"`

	// ExplicitGroups defines predefined partition groups. Each sub-slice contains pod names
	// that form one partition group. Mutually exclusive with NumPartitions.
	ExplicitGroups [][]string `json:"explicit-groups,omitempty"`

	// NumPartitions randomly distributes entities into N partitions
	// (mutually exclusive with ExplicitGroups).
	NumPartitions *value.Value[uint] `json:"num-partitions,omitempty"`

	// SelectiveAccessRules defines pods with restricted access to specific groups.
	// Optional: if empty, no selective access restrictions are applied.
	SelectiveAccessRules []SelectiveAccessRule `json:"selective-access-rules,omitempty"`
}

func (c *PodNameStrategyConfig) Validate() error {
	if c.ExplicitGroups != nil && c.NumPartitions != nil {
		return fmt.Errorf("cannot specify both ExplicitGroups and NumPartitions")
	}

	if c.ExplicitGroups == nil && c.NumPartitions == nil {
		return fmt.Errorf("must specify either ExplicitGroups or NumPartitions")
	}

	if len(c.TargetPods) > 0 && c.NumPartitions == nil {
		return fmt.Errorf("PodNameConfig.TargetPods only valid with NumPartitions")
	}

	if err := validateSelectiveAccessRulesConfig(c.SelectiveAccessRules, "PodNameConfig"); err != nil {
		return err
	}

	return nil
}

// Config configures partition generation with strategy-based selection.
// Exactly one of LabelConfig or PodNameConfig must be set to determine the strategy.
type Config struct {
	// Name is the prefix for the generated workflow name.
	// Defaults to strategy-specific prefix if not specified.
	Name string `json:"name,omitempty"`

	// Direction specifies the traffic direction to affect (To, From, Both).
	// Defaults to Both if not specified.
	Direction v1alpha1.Direction `json:"direction,omitempty"`

	// Duration specifies how long the partition chaos should run.
	// If nil, partitions run indefinitely until manually stopped.
	Duration *value.Duration `json:"duration,omitempty"`

	// FilterOverlaps removes entities that appear in multiple groups if true.
	// When false (default), overlapping entities are isolated from all others.
	// When true, overlapping entities are filtered out (act as bridges).
	FilterOverlaps bool `json:"filter-overlaps,omitempty"`

	// Strategy-specific configuration (exactly one must be set):
	// LabelConfig enables label-based partitioning.
	// Mutually exclusive with PodNameConfig.
	LabelConfig *LabelStrategyConfig `json:"label-config,omitempty"`

	// PodNameConfig enables pod-name based partitioning.
	// Mutually exclusive with LabelConfig.
	PodNameConfig *PodNameStrategyConfig `json:"pod-name-config,omitempty"`
}

// Validate checks that the configuration is valid for the selected strategy.
func (c *Config) Validate() error {
	if c.LabelConfig == nil && c.PodNameConfig == nil {
		return fmt.Errorf("must specify either LabelConfig or PodNameConfig")
	}

	if c.LabelConfig != nil && c.PodNameConfig != nil {
		return fmt.Errorf("cannot specify both LabelConfig and PodNameConfig")
	}

	if c.LabelConfig != nil {
		if err := c.LabelConfig.Validate(); err != nil {
			return fmt.Errorf("invalid LabelConfig: %w", err)
		}
	}

	if c.PodNameConfig != nil {
		if err := c.PodNameConfig.Validate(); err != nil {
			return fmt.Errorf("invalid PodNameConfig: %w", err)
		}
	}

	return nil
}

// DefaultConfig returns the default configuration for the partition generator.
// Note: Either LabelConfig or PodNameConfig must be provided at build time.
func DefaultConfig() Config {
	return Config{
		Direction: v1alpha1.Both,
	}
}
