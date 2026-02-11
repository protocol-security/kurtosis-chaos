// Package chaos provides configuration types and interfaces for Chaos Mesh experiments.
//
// Each chaos type (network, pod, I/O, stress, time) has a Config struct with fuzzing-capable
// value fields, a Validate method, and an [Embedder] that produces v1alpha1 specs.
// [TemplateConfig] wraps a single fault or suspend step; [WorkflowConfig] composes templates,
// nested workflows, and generator references into a Chaos Mesh Workflow.
//
// Static YAML workflows and generator plugins both satisfy [WorkflowGenerator]. Generators
// register via [Register] / [MustRegister] and are resolved by name through [GeneratorRef].
// Built-in generators live under chaos/generators and self-register via init():
//
//	import _ "github.com/protocol-security/kurtosis-chaos/chaos/generators"
package chaos
