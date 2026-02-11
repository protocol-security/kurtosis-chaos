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

// podNameStrategy implements SelectorStrategy using explicit pod names.
// It partitions pods based on their exact names.
type podNameStrategy struct{}

// NewPodNameStrategy creates a new pod-name based selector strategy.
func NewPodNameStrategy() SelectorStrategy {
	return &podNameStrategy{}
}

// QueryAllEntities fetches the name of all pods in the targeted namespace.
func (s *podNameStrategy) QueryAllEntities(
	ctx context.Context,
	rt runtime.Reader,
) ([]string, error) {
	log := logging.G(ctx).WithFields(logrus.Fields{
		logging.ModuleKey:    "partition",
		logging.ComponentKey: "pod-name",
		logging.MethodKey:    "QueryAllEntities",
		logging.NamespaceKey: rt.Namespace(),
	})

	podList, err := rt.ListPods(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	podNames := make([]string, 0, len(podList.Items))
	for i := range podList.Items {
		podNames = append(podNames, podList.Items[i].Name)
	}

	sort.Strings(podNames)
	log.WithField("count", len(podNames)).Debug("found pods")

	return podNames, nil
}

// ValidateEntities checks that all specified pod names exist in runtime.
func (s *podNameStrategy) ValidateEntities(
	ctx context.Context,
	rt runtime.Reader,
	podNames []string,
) error {
	log := logging.G(ctx).WithFields(logrus.Fields{
		logging.ModuleKey:    "partition",
		logging.ComponentKey: "pod-name",
		logging.MethodKey:    "ValidateEntities",
		logging.NamespaceKey: rt.Namespace(),
	})

	podList, err := rt.ListPods(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}

	existingPods := make(map[string]bool)
	for i := range podList.Items {
		existingPods[podList.Items[i].Name] = true
	}

	missingPods := make([]string, 0)
	for _, podName := range podNames {
		if !existingPods[podName] {
			missingPods = append(missingPods, podName)
		}
	}

	if len(missingPods) > 0 {
		return fmt.Errorf("pods do not exist in namespace %s: %v", rt.Namespace(), missingPods)
	}

	log.WithField("count", len(podNames)).Debug("validated pods")
	return nil
}

// ComputePartitionSpecs computes partition specs from pod name groups.
// Uses simple 1:1 mapping: one group → one spec.
//
// Each spec isolates pods in one group from all pods in other groups.
// Overlapping pods (appearing in multiple groups) are naturally handled:
// they appear in multiple impact selectors and get isolated from everyone.
//
// Examples:
//
//	Non-overlapping: [["a","b"], ["c","d"]] → 2 specs
//	  - Spec 0: impact={a,b}, target={c,d}
//	  - Spec 1: impact={c,d}, target={a,b}
//
//	Overlapping: [["a","b","c"], ["c","d","e"]] → 2 specs
//	  - Spec 0: impact={a,b,c}, target={d,e}
//	  - Spec 1: impact={c,d,e}, target={a,b}
//	  - Result: "c" is in both impacts, isolated from everyone
//
//	If you want overlapping pods to be bridges (not partitioned), filter them out first:
//	  groups := filterOverlappingPods([["a","b","c"], ["c","d","e"]]) → [["a","b"], ["d","e"]]
func (s *podNameStrategy) ComputePartitionSpecs(
	groups [][]string,
	direction v1alpha1.Direction,
	duration *value.Duration,
) ([]PartitionSpec, error) {
	if len(groups) == 0 {
		return nil, fmt.Errorf("partition groups cannot be empty")
	}

	cleaned, err := validateAndCleanGroups(groups, "pod name")
	if err != nil {
		return nil, fmt.Errorf("invalid partition groups: %w", err)
	}

	allPods := allUniqueItems(cleaned)
	specs := make([]PartitionSpec, 0, len(cleaned))

	for _, group := range cleaned {
		targetPods := complementSet(group, allPods)

		if len(targetPods) == 0 {
			continue
		}

		impactSpec := chaos.SelectorConfig{PodNames: group}
		targetSpec := chaos.SelectorConfig{PodNames: targetPods}

		spec := NewPartitionSpec(impactSpec, targetSpec, direction, duration)
		specs = append(specs, spec)
	}

	return specs, nil
}

// validateSelectivePodsNotInGroups ensures selective access pods are external
// observers not in any partition group. Returns error if any selective pod
// is found in the partition groups.
func (s *podNameStrategy) validateSelectivePodsNotInGroups(
	rules []SelectiveAccessRule,
	groups [][]string,
) error {
	groupPods := make(map[string]bool)
	for _, group := range groups {
		for _, podName := range group {
			groupPods[podName] = true
		}
	}

	for _, rule := range rules {
		if groupPods[rule.PodName] {
			return fmt.Errorf("selective access pod %q cannot be in partition groups", rule.PodName)
		}
	}

	return nil
}

func (s *podNameStrategy) ComputeSelectiveAccessSpecs(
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

	if err := s.validateSelectivePodsNotInGroups(rules, entityGroups); err != nil {
		return nil, err
	}

	specs := []PartitionSpec{}

	for _, rule := range rules {
		for groupIdx, podNames := range entityGroups {
			if len(podNames) == 0 {
				continue
			}

			allowed := slices.Contains(rule.AllowedGroupIndices, uint(groupIdx)) //nolint:gosec // range index

			if !allowed {
				impactSpec := chaos.SelectorConfig{
					PodNames: []string{rule.PodName},
				}
				targetSpec := chaos.SelectorConfig{
					PodNames: podNames,
				}

				spec := NewPartitionSpec(impactSpec, targetSpec, direction, duration)
				specs = append(specs, spec)
			}
		}
	}

	return specs, nil
}

func (s *podNameStrategy) GetName() string {
	return "pod-name-partition"
}

func (s *podNameStrategy) GetDefaultPrefix() string {
	return "pod-partition"
}
