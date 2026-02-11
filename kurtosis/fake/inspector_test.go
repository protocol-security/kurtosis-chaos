package fake_test

import (
	"context"
	"regexp"
	"testing"

	"github.com/protocol-security/kurtosis-chaos/kurtosis/fake"

	"github.com/kurtosis-tech/kurtosis/api/golang/core/lib/services"
	"github.com/stretchr/testify/require"
)

func TestInspector_GetEnclaveName(t *testing.T) {
	t.Parallel()
	inspector := fake.NewReader("test-enclave")
	require.Equal(t, "test-enclave", inspector.EnclaveName())
}

func TestInspector_GetNamespace(t *testing.T) {
	t.Parallel()
	inspector := fake.NewReader("my-enclave")
	require.Equal(t, "kt-my-enclave", inspector.Namespace())
}

func TestInspector_GetServiceNames(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("returns configured services", func(t *testing.T) {
		t.Parallel()
		inspector := fake.NewReader("test-enclave",
			fake.WithServices("server-1", "server-2", "server-3"),
		)

		svcNames, err := inspector.GetServiceNames(ctx)
		require.NoError(t, err)
		require.Len(t, svcNames, 3)
		require.Equal(t, "server-1", string(svcNames[0]))
		require.Equal(t, "server-2", string(svcNames[1]))
		require.Equal(t, "server-3", string(svcNames[2]))
	})

	t.Run("returns empty list when no services configured", func(t *testing.T) {
		t.Parallel()
		inspector := fake.NewReader("test-enclave")

		svcNames, err := inspector.GetServiceNames(ctx)
		require.NoError(t, err)
		require.Empty(t, svcNames)
	})
}

func TestInspector_GetMatchingServiceNames(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	inspector := fake.NewReader("test-enclave",
		fake.WithServices("server-1", "server-2", "worker-1", "worker-2"),
	)

	t.Run("matches service names with regex", func(t *testing.T) {
		t.Parallel()
		regex := regexp.MustCompile("^server-.*")
		matches, err := inspector.GetMatchingServiceNames(ctx, regex)

		require.NoError(t, err)
		require.Len(t, matches, 2)
		require.Equal(t, services.ServiceName("server-1"), matches[0])
		require.Equal(t, services.ServiceName("server-2"), matches[1])
	})

	t.Run("returns empty list when no matches", func(t *testing.T) {
		t.Parallel()
		regex := regexp.MustCompile("^database-.*")
		matches, err := inspector.GetMatchingServiceNames(ctx, regex)

		require.NoError(t, err)
		require.Empty(t, matches)
	})

	t.Run("matches all services with wildcard regex", func(t *testing.T) {
		t.Parallel()
		regex := regexp.MustCompile(".*")
		matches, err := inspector.GetMatchingServiceNames(ctx, regex)

		require.NoError(t, err)
		require.Len(t, matches, 4)
	})
}

func TestInspector_EnclaveExists(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("returns true by default", func(t *testing.T) {
		t.Parallel()
		inspector := fake.NewReader("test-enclave")
		exists, err := inspector.EnclaveExists(ctx)
		require.NoError(t, err)
		require.True(t, exists)
	})

	t.Run("returns false when configured", func(t *testing.T) {
		t.Parallel()
		inspector := fake.NewReader("test-enclave",
			fake.WithEnclaveExists(false),
		)
		exists, err := inspector.EnclaveExists(ctx)
		require.NoError(t, err)
		require.False(t, exists)
	})
}

func TestInspector_IsPackageRunning(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("returns true by default", func(t *testing.T) {
		t.Parallel()
		inspector := fake.NewReader("test-enclave")
		running, err := inspector.IsPackageRunning(ctx)
		require.NoError(t, err)
		require.True(t, running)
	})

	t.Run("returns false when configured", func(t *testing.T) {
		t.Parallel()
		inspector := fake.NewReader("test-enclave",
			fake.WithPackageRunning(false),
		)
		running, err := inspector.IsPackageRunning(ctx)
		require.NoError(t, err)
		require.False(t, running)
	})
}
