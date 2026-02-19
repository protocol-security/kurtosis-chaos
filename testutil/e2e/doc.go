// Package e2e provides a unified test environment for end-to-end tests that need a running
// Kubernetes cluster with Chaos Mesh and Kurtosis.
//
// Typical usage:
//
//	env := e2e.NewTestEnvironment(t, cfg, e2e.WithStartPackage(), e2e.WithTimeout(5*time.Minute))
//	handle, err := env.Inject(env.Ctx(), myWorkflow)
//	// ... assert on env.Reader() while chaos runs ...
//	wf, err := handle.Wait(env.Ctx())
package e2e
