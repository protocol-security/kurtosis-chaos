// Package e2e provides helpers for end-to-end tests that need a running
// Kubernetes cluster with Chaos Mesh and Kurtosis.
//
// For tests that manage their own enclave lifecycle (e.g. session tests), use
// [NewTestContext] and [CleanupEnclaves]:
//
//	ctx := e2e.NewTestContext(t, e2e.WithTimeout(15*time.Minute))
//	e2e.CleanupEnclaves(t, ctx, "enclave-1", "enclave-2")
//
// For tests that need a fully-wired enclave with runtime and chaos injection,
// use [NewTestEnvironment]:
//
//	env := e2e.NewTestEnvironment(t, cfg, e2e.WithStartPackage(), e2e.WithTimeout(5*time.Minute))
//	handle, err := env.Inject(env.Ctx(), myWorkflow)
//	// ... assert on env.Reader() while chaos runs ...
//	wf, err := handle.Wait(env.Ctx())
package e2e
