package partition

import (
	"context"
	"fmt"
	"slices"
	"sort"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	"github.com/sirupsen/logrus"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/protocol-security/kurtosis-chaos/chaos"
	"github.com/protocol-security/kurtosis-chaos/logging"
	"github.com/protocol-security/kurtosis-chaos/runtime"
	"github.com/protocol-security/kurtosis-chaos/value"
)

// labelStrategy implements SelectorStrategy using Kubernetes label selectors.
// It partitions pods based on their label values for a specific label key.
type labelStrategy struct {
	labelKey        string
	baseExpressions []metav1.LabelSelectorRequirement
}

// LabelStrategyOption is a functional option for configuring labelStrategy.
type LabelStrategyOption func(*labelStrategy)

// WithBaseExpressions sets base expressions that are prepended to all selectors.
func WithBaseExpressions(exprs []metav1.LabelSelectorRequirement) LabelStrategyOption {
	return func(s *labelStrategy) {
		s.baseExpressions = exprs
	}
}

// NewLabelStrategy creates a new label-based selector strategy.
func NewLabelStrategy(labelKey string, opts ...LabelStrategyOption) SelectorStrategy {
	s := &labelStrategy{
		labelKey: labelKey,
	}

	for _, opt := range opts {
		opt(s)
	}

	return s
}

func (s *labelStrategy) QueryAllEntities(ctx context.Context, rt runtime.Reader) ([]string, error) {
	log := logging.G(ctx).WithFields(logrus.Fields{
		logging.ModuleKey:    "partition",
		logging.ComponentKey: "label",
		logging.MethodKey:    "QueryAllEntities",
		logging.NamespaceKey: rt.Namespace(),
		"label-key":          s.labelKey,
	})

	podList, err := rt.ListPods(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	values := make([]string, 0)

	for i := range podList.Items {
		if labelValue, exists := podList.Items[i].Labels[s.labelKey]; exists {
			if !seen[labelValue] {
				seen[labelValue] = true
				values = append(values, labelValue)
			}
		}
	}

	if len(values) == 0 {
		return nil, fmt.Errorf("no pods found with label key %q in namespace %s", s.labelKey, rt.Namespace())
	}

	sort.Strings(values)
	log.WithField("count", len(values)).Debug("found unique label values")

	return values, nil
}

func (s *labelStrategy) ValidateEntities(
	ctx context.Context,
	rt runtime.Reader,
	entities []string,
) error {
	log := logging.G(ctx).WithFields(logrus.Fields{
		logging.ModuleKey:    "partition",
		logging.ComponentKey: "label",
		logging.MethodKey:    "ValidateEntities",
		logging.NamespaceKey: rt.Namespace(),
		"label-key":          s.labelKey,
	})

	podList, err := rt.ListPods(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}

	existingValues := make(map[string]bool)
	for i := range podList.Items {
		if labelValue, exists := podList.Items[i].Labels[s.labelKey]; exists {
			existingValues[labelValue] = true
		}
	}

	missingValues := make([]string, 0)
	for _, entity := range entities {
		if !existingValues[entity] {
			missingValues = append(missingValues, entity)
		}
	}

	if len(missingValues) > 0 {
		return fmt.Errorf("no pods found with label %s in %v in namespace %s",
			s.labelKey, missingValues, rt.Namespace())
	}

	log.WithField("count", len(entities)).Debug("validated label values")
	return nil
}

// ComputePartitionSpecs computes partition specs using label expressions.
// Uses simple 1:1 mapping: one group → one spec with label expressions.
//
// Each spec uses label selectors to isolate pods with label values in one group
// from pods with label values in other groups.
//
// This approach leverages chaos Mesh expression selectors (In operator) for:
//   - Automatic pod selection (no need to enumerate pod names)
//   - Scalability (new pods with matching labels get selected automatically)
//   - Flexibility (label-based logical grouping)
//
// Examples:
//
//	Input: labelKey="client-type", groups=[["geth","nethermind"], ["besu","erigon"]]
//	Output: 2 specs
//	  - Spec 0: impact={client-type In [geth,nethermind]}, target={client-type In [besu,erigon]}
//	  - Spec 1: impact={client-type In [besu,erigon]}, target={client-type In [geth,nethermind]}
//
//	Overlapping groups: labelKey="group", groups=[["0","1"], ["1","2"]]
//	Output: 2 specs
//	  - Spec 0: impact={group In [0,1]}, target={group In [2]}
//	  - Spec 1: impact={group In [1,2]}, target={group In [0]}
//	  - Result: Pods with label "group: 1" match BOTH impacts, isolated from everyone
//
//	If you want overlapping values to be bridges (not partitioned), filter them first:
//	  groups := FilterOverlappingValues([["0","1"], ["1","2"]]) → [["0"], ["2"]]
func (s *labelStrategy) ComputePartitionSpecs(
	groups [][]string,
	direction v1alpha1.Direction,
	duration *value.Duration,
) ([]PartitionSpec, error) {
	if s.labelKey == "" {
		return nil, fmt.Errorf("label key cannot be empty")
	}

	if len(groups) == 0 {
		return nil, fmt.Errorf("partition groups cannot be empty")
	}

	cleaned, err := validateAndCleanGroups(groups, "label value")
	if err != nil {
		return nil, fmt.Errorf("invalid partition groups: %w", err)
	}

	allValues := allUniqueItems(cleaned)
	specs := make([]PartitionSpec, 0, len(cleaned))

	for _, group := range cleaned {
		targetValues := complementSet(group, allValues)

		if len(targetValues) == 0 {
			continue
		}

		impactExpr := metav1.LabelSelectorRequirement{
			Key:      s.labelKey,
			Operator: metav1.LabelSelectorOpIn,
			Values:   group,
		}

		targetExpr := metav1.LabelSelectorRequirement{
			Key:      s.labelKey,
			Operator: metav1.LabelSelectorOpIn,
			Values:   targetValues,
		}

		impactSpec := chaos.SelectorConfig{Expressions: s.withBase(impactExpr)}
		targetSpec := chaos.SelectorConfig{Expressions: s.withBase(targetExpr)}

		spec := NewPartitionSpec(impactSpec, targetSpec, direction, duration)
		specs = append(specs, spec)
	}

	return specs, nil
}

func (s *labelStrategy) ComputeSelectiveAccessSpecs(
	entityGroups [][]string,
	rules []SelectiveAccessRule,
	direction v1alpha1.Direction,
	duration *value.Duration,
) ([]PartitionSpec, error) {
	if len(rules) == 0 {
		return []PartitionSpec{}, nil
	}

	if err := validateSelectiveAccessRules(rules, len(entityGroups)); err != nil {
		return nil, err
	}

	specs := []PartitionSpec{}

	for _, rule := range rules {
		for groupIdx, labelValues := range entityGroups {
			if len(labelValues) == 0 {
				continue
			}

			allowed := slices.Contains(rule.AllowedGroupIndices, uint(groupIdx)) //nolint:gosec // range index

			if !allowed {
				// Base expressions are not applied to the impact selector because selective
				// access targets a specific pod by name regardless of label scope. The pod
				// is always an external observer, so scoping it further via label expressions
				// would incorrectly no-op the rule when the pod doesn't match base labels.
				impactSpec := chaos.SelectorConfig{
					PodNames: []string{rule.PodName},
				}

				targetExpr := metav1.LabelSelectorRequirement{
					Key:      s.labelKey,
					Operator: metav1.LabelSelectorOpIn,
					Values:   labelValues,
				}

				targetSpec := chaos.SelectorConfig{Expressions: s.withBase(targetExpr)}

				spec := NewPartitionSpec(impactSpec, targetSpec, direction, duration)
				specs = append(specs, spec)
			}
		}
	}

	return specs, nil
}

// withBase prepends expr to the base expressions.
func (s *labelStrategy) withBase(
	expr metav1.LabelSelectorRequirement,
) []metav1.LabelSelectorRequirement {
	exprs := make([]metav1.LabelSelectorRequirement, 0, 1+len(s.baseExpressions))
	exprs = append(exprs, expr)
	exprs = append(exprs, s.baseExpressions...)
	return exprs
}

func (s *labelStrategy) GetName() string {
	return "label-partition"
}

func (s *labelStrategy) GetDefaultPrefix() string {
	return "label-partition"
}
