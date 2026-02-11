// Package partition generates network partition workflows that isolate groups of pods.
//
// Two strategies determine how pods are selected and grouped:
//   - Label-based ([LabelStrategyConfig]): partitions pods by label values using expression
//     selectors, so new pods with matching labels are automatically included.
//   - Pod-name-based ([PodNameStrategyConfig]): partitions pods by exact name.
//
// Both strategies support explicit groups, random distribution via NumPartitions, and
// selective access rules ([SelectiveAccessRule]) that restrict individual pods to communicate
// with only a subset of partition groups.
//
// The generator self-registers as "partition" via init() and is included by importing the
// parent generators package:
//
//	import _ "github.com/protocol-security/kurtosis-chaos/chaos/generators"
package partition
