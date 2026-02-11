package partition

import (
	"context"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"

	"github.com/protocol-security/kurtosis-chaos/runtime"
	"github.com/protocol-security/kurtosis-chaos/value"
)

// SelectorStrategy abstracts entity selection and partition spec computation.
// Different strategies implement ways to select and partition pods
// (by labels, names, etc).
type SelectorStrategy interface {
	// QueryAllEntities queries runtime for all available entities
	// (e.g., pod names or label values). This is used for random group
	// generation when no explicit entities are specified.
	QueryAllEntities(ctx context.Context, rt runtime.Reader) ([]string, error)

	// ValidateEntities validates that the specified entities exist in
	// the runtime. Returns error if any entities don't exist or can't
	// be validated.
	ValidateEntities(ctx context.Context, rt runtime.Reader, entities []string) error

	// ComputePartitionSpecs creates partition specs from entity groups
	// using strategy-specific selectors. The strategy determines how
	// pods are selected (label expressions, pod names, etc).
	ComputePartitionSpecs(
		groups [][]string,
		direction v1alpha1.Direction,
		duration *value.Duration,
	) ([]PartitionSpec, error)

	// ComputeSelectiveAccessSpecs creates partition specs that restrict
	// specific pods to communicate with only a subset of partition groups.
	// Returns empty slice if no rules provided.
	ComputeSelectiveAccessSpecs(
		entityGroups [][]string,
		rules []SelectiveAccessRule,
		direction v1alpha1.Direction,
		duration *value.Duration,
	) ([]PartitionSpec, error)

	// GetName returns the strategy name for logging and identification.
	GetName() string

	// GetDefaultPrefix returns the default workflow name prefix for this strategy.
	GetDefaultPrefix() string
}
