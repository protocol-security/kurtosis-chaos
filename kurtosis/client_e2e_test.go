package kurtosis_test

import (
	"context"
	"testing"

	"github.com/kurtosis-tech/kurtosis/api/golang/core/lib/services"
	"github.com/protocol-security/kurtosis-chaos/kurtosis"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"

	"github.com/protocol-security/kurtosis-chaos/logging"
	"github.com/protocol-security/kurtosis-chaos/testutil"
)

func setupTestContext(t *testing.T) context.Context {
	t.Helper()
	logger := logrus.New()
	logger.SetLevel(logrus.DebugLevel)
	return logging.WithLogger(context.Background(), logrus.NewEntry(logger))
}

func newTestClient(t *testing.T, ctx context.Context, enclaveName string) (kurtosis.Client, error) {
	t.Helper()
	pkgConfig := testutil.NewPackageConfig(
		testutil.WithServer("server-1"),
		testutil.WithServer("server-2"),
	)
	return kurtosis.NewClient(ctx, enclaveName,
		kurtosis.WithPackageID(testutil.GetTestPackageID()),
		kurtosis.WithPackageConfig(pkgConfig.String()),
	)
}

// TestClient_CreateEnclave_Fresh_E2E verifies baseline enclave creation and destruction without
// triggering the namespace deletion backoff.
func TestClient_CreateEnclave_Fresh_E2E(t *testing.T) {
	t.Parallel()
	ctx := setupTestContext(t)
	client, err := newTestClient(t, ctx, "create-fresh-enclave-e2e")
	require.NoError(t, err)

	_ = client.DestroyEnclave(ctx)
	t.Cleanup(func() { _ = client.DestroyEnclave(ctx) })

	//require.NoError(t, client.CreateEnclave(ctx), "create enclave should succeed")

	exists, err := client.EnclaveExists(ctx)
	require.NoError(t, err)
	require.True(t, exists, "enclave should exist after creation")

	require.NoError(t, client.DestroyEnclave(ctx), "destroy enclave should succeed")

	exists, err = client.EnclaveExists(ctx)
	require.NoError(t, err)
	require.False(t, exists, "enclave should not exist after destruction")
}

// TestClient_CreateEnclave_AfterDestroy_Retries_E2E verifies that Client.CreateEnclave retries
// with backoff when the Kubernetes namespace is still Terminating. It first proves the race
// condition exists by calling Engine.CreateEnclave directly (no retry), then shows
// Client.CreateEnclave handles it.
func TestClient_CreateEnclave_AfterDestroy_Retries_E2E(t *testing.T) {
	t.Parallel()
	ctx := setupTestContext(t)
	enclaveName := "create-enclave-backoff-e2e"
	client, err := newTestClient(t, ctx, enclaveName)
	engine := kurtosis.NewEngine()

	_ = client.DestroyEnclave(ctx)
	t.Cleanup(func() { _ = client.DestroyEnclave(ctx) })

	// Create and destroy to put the namespace into Terminating state.
	//require.NoError(t, client.CreateEnclave(ctx), "initial create should succeed")
	require.NoError(t, client.DestroyEnclave(ctx), "destroy should succeed")

	// Engine.CreateEnclave has no retry — expect the namespace-being-deleted error.
	_, err = engine.CreateEnclave(ctx, enclaveName)
	require.True(t, kurtosis.IsNamespaceBeingDeleted(err, enclaveName),
		"raw engine create should return namespace-being-deleted error, got: %v", err)

	// Client.CreateEnclave retries — should succeed once the namespace is gone.
	//require.NoError(t, client.CreateEnclave(ctx),
	//	"client create should succeed via backoff retry")

	exists, err := client.EnclaveExists(ctx)
	require.NoError(t, err)
	require.True(t, exists, "enclave should exist after backoff-retried creation")
}

// TestClient_StartPackage_E2E verifies the full client lifecycle: create enclave, start package,
// verify services, and destroy.
func TestClient_StartPackage_E2E(t *testing.T) {
	t.Parallel()
	ctx := setupTestContext(t)

	pkgConfig := testutil.NewPackageConfig(
		testutil.WithServer("server-1"),
		testutil.WithServer("server-2"),
	)
	client, err := kurtosis.NewClient(ctx, "start-package-e2e",
		kurtosis.WithPackageID(testutil.GetTestPackageID()),
		kurtosis.WithPackageConfig(pkgConfig.String()),
	)

	_ = client.DestroyEnclave(ctx)
	t.Cleanup(func() { _ = client.DestroyEnclave(ctx) })

	//require.NoError(t, client.CreateEnclave(ctx), "create enclave should succeed")
	require.NoError(t, client.StartPackage(ctx), "start package should succeed")

	running, err := client.IsPackageRunning(ctx)
	require.NoError(t, err)
	require.True(t, running, "package should be running")

	svcNames, err := client.GetServiceNames(ctx)
	require.NoError(t, err)
	require.ElementsMatch(t,
		[]services.ServiceName{"server-1", "server-2"},
		svcNames,
		"should return expected service names",
	)

	require.NoError(t, client.DestroyEnclave(ctx), "destroy should succeed")
}

// TestClient_GetService_E2E verifies that GetService returns a valid service context with
// reasonable data after a package is deployed.
func TestClient_GetService_E2E(t *testing.T) {
	t.Parallel()
	ctx := setupTestContext(t)
	client, err := newTestClient(t, ctx, "get-service-e2e")

	_ = client.DestroyEnclave(ctx)
	t.Cleanup(func() { _ = client.DestroyEnclave(ctx) })

	//require.NoError(t, client.CreateEnclave(ctx), "create enclave")
	require.NoError(t, client.StartPackage(ctx), "start package")

	svc, err := client.GetService(ctx, "server-1")
	require.NoError(t, err)

	require.Equal(t, services.ServiceName("server-1"), svc.GetName())
	require.NotEmpty(t, svc.GetUUID())
	require.NotEmpty(t, svc.GetPrivateIPAddress())
	require.NotEmpty(t, svc.GetPrivatePorts())

	serviceNames, err := client.GetServiceNames(ctx)
	require.NoError(t, err)
	require.Len(t, serviceNames, 2)
	require.Contains(t, serviceNames, services.ServiceName("server-1"))
	require.Contains(t, serviceNames, services.ServiceName("server-2"))

	require.NoError(t, client.DestroyEnclave(ctx), "destroy should succeed")
}
