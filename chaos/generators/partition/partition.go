package partition

import (
	"fmt"
	"sort"
)

// validateSelectiveAccessRules performs runtime validation with actual group count.
func validateSelectiveAccessRules(rules []SelectiveAccessRule, numGroups int) error {
	for i, rule := range rules {
		for _, idx := range rule.AllowedGroupIndices {
			if numGroups <= 0 || idx >= uint(numGroups) { //nolint:gosec // numGroups is from len()
				return fmt.Errorf("selective-access-rules[%d]: group index %d exceeds max index %d", i, idx, numGroups-1)
			}
		}
	}
	return nil
}

// FilterOverlappingItems removes items that appear in multiple groups.
// Use this when you want overlapping items to act as bridges (not partitioned).
//
// Example:
//
//	Input:  [["a","b","c"], ["c","d","e"]]
//	Output: [["a","b"], ["d","e"]]  (item "c" removed from both groups)
func FilterOverlappingItems(groups [][]string) [][]string {
	itemCount := make(map[string]int)
	for _, group := range groups {
		for _, item := range group {
			itemCount[item]++
		}
	}

	filtered := make([][]string, 0, len(groups))
	for _, group := range groups {
		nonOverlapping := []string{}
		for _, item := range group {
			if itemCount[item] == 1 {
				nonOverlapping = append(nonOverlapping, item)
			}
		}

		if len(nonOverlapping) > 0 {
			filtered = append(filtered, nonOverlapping)
		}
	}

	return filtered
}

// complementSet returns all items in fullSet that are NOT in subset.
// Useful for computing target selectors that exclude impact items.
func complementSet(subset, fullSet []string) []string {
	subsetMap := make(map[string]bool)
	for _, item := range subset {
		subsetMap[item] = true
	}

	complement := make([]string, 0, len(fullSet)-len(subset))
	for _, item := range fullSet {
		if !subsetMap[item] {
			complement = append(complement, item)
		}
	}

	return complement
}

// allUniqueItems flattens nested groups, deduplicates, and sorts items.
// Returns all unique items from all groups as a sorted slice.
func allUniqueItems(groups [][]string) []string {
	itemSet := make(map[string]bool)
	for _, group := range groups {
		for _, item := range group {
			itemSet[item] = true
		}
	}

	allItems := make([]string, 0, len(itemSet))
	for item := range itemSet {
		allItems = append(allItems, item)
	}
	sort.Strings(allItems)

	return allItems
}

// deduplicateAndSort removes duplicates and sorts pod names for deterministic output.
func deduplicateAndSort(podNames []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, len(podNames))

	for _, name := range podNames {
		if !seen[name] {
			seen[name] = true
			result = append(result, name)
		}
	}

	sort.Strings(result)
	return result
}

// validateAndCleanGroups deduplicates, sorts, and validates string groups.
// entityType is used in error messages (e.g., "pod name", "label value").
func validateAndCleanGroups(groups [][]string, entityType string) ([][]string, error) {
	cleaned := make([][]string, 0, len(groups))

	for i, group := range groups {
		if len(group) == 0 {
			continue
		}

		deduped := deduplicateAndSort(group)
		if len(deduped) == 0 {
			continue
		}

		for _, item := range deduped {
			if item == "" {
				return nil, fmt.Errorf("group %d contains empty %s", i, entityType)
			}
		}

		cleaned = append(cleaned, deduped)
	}

	if len(cleaned) == 0 {
		return nil, fmt.Errorf("no valid groups after cleanup")
	}

	return cleaned, nil
}
