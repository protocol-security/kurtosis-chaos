// Package runtime provides read-only access to an enclave's Kubernetes resources.
//
// [Reader] composes Kurtosis service discovery, controller-runtime Get/List, typed pod and
// event access, and log streaming into a single interface. Plugins accept Reader directly.
// Internal consumers should declare narrower interfaces ([PodReader], [LogStreamer],
// [EventWatcher]) to limit coupling.
//
// Use [NewReaderFromConfig] to build a Reader from a REST config, or [NewReader] when K8s
// clients already exist.
//
// Test doubles live in the fake subpackage.
package runtime
