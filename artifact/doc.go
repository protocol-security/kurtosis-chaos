// Package artifact provides the Collector interface and Manager for gathering diagnostic
// data from Kubernetes pods during chaos experiments.
//
// Collectors implement a Start/Stop lifecycle: Start launches background work and returns
// immediately, Stop signals shutdown and blocks until the collector drains or the context
// expires. The Manager coordinates multiple collectors, giving each a scoped substore so
// artifacts are organized by collector name.
//
// Built-in collectors are registered via init() in sub-packages under collectors/. Import
// the parent package with a blank import to auto-register all defaults:
//
//	import _ "github.com/protocol-security/kurtosis-chaos/artifact/collectors"
package artifact
