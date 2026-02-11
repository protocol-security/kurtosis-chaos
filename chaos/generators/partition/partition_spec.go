package partition

import (
	"fmt"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"

	"github.com/protocol-security/kurtosis-chaos/chaos"
	"github.com/protocol-security/kurtosis-chaos/value"
)

// PartitionSpec defines a single network partition isolation rule.
// It is a pure data structure with no runtime dependencies.
// One PartitionSpec maps to one NetworkConfig template in the generated workflow.
type PartitionSpec struct {
	// Impact selector spec - defines which pods to isolate
	Impact chaos.SelectorConfig

	// Target selector spec - defines which pods to isolate from
	Target chaos.SelectorConfig

	// Direction specifies the traffic direction to affect (To, From, Both)
	Direction v1alpha1.Direction

	// Duration for this specific partition template.
	// If nil, the partition runs indefinitely until manually stopped.
	Duration *value.Duration
}

// Validate checks that the PartitionSpec has valid field values.
func (ps *PartitionSpec) Validate() error {
	if err := ps.Impact.Validate(); err != nil {
		return fmt.Errorf("invalid impact selector: %w", err)
	}

	if err := ps.Target.Validate(); err != nil {
		return fmt.Errorf("invalid target selector: %w", err)
	}

	if ps.Direction != v1alpha1.To && ps.Direction != v1alpha1.From && ps.Direction != v1alpha1.Both {
		return fmt.Errorf("invalid direction: %s (must be To, From, or Both)", ps.Direction)
	}

	return nil
}

// ToTemplate converts the PartitionSpec to a chaos template specification.
func (ps *PartitionSpec) ToTemplate(templateName string) (chaos.TemplateConfig, error) {
	target := ps.Target
	tmpl := chaos.TemplateConfig{
		Name: &templateName,
		Fault: &chaos.FaultConfig{
			Network: &chaos.NetworkConfig{
				Direction:      ps.Direction,
				ImpactSelector: ps.Impact,
				TargetSelector: &target,
				Partition:      &chaos.Partition{},
			},
		},
	}
	if ps.Duration != nil {
		dur := *ps.Duration
		tmpl.Fault.Duration = &dur
	}
	if err := tmpl.Validate(); err != nil {
		return chaos.TemplateConfig{}, fmt.Errorf("invalid template: %w", err)
	}
	return tmpl, nil
}

// NewPartitionSpec creates a partition spec with the given parameters.
func NewPartitionSpec(
	impact, target chaos.SelectorConfig,
	direction v1alpha1.Direction,
	duration *value.Duration,
) PartitionSpec {
	return PartitionSpec{
		Impact:    impact,
		Target:    target,
		Direction: direction,
		Duration:  duration,
	}
}
