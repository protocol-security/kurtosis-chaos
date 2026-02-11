package fake_test

import (
	"context"
	"errors"
	"testing"

	"github.com/protocol-security/kurtosis-chaos/kurtosis/fake"
	"github.com/stretchr/testify/require"
)

func TestClient_DefaultState(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	c := fake.NewClient("test-enclave")

	exists, err := c.EnclaveExists(ctx)
	require.NoError(t, err)
	require.True(t, exists)

	running, err := c.IsPackageRunning(ctx)
	require.NoError(t, err)
	require.False(t, running)
}

func TestClient_LifecycleSimulation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	c := fake.NewClient("test-enclave", fake.WithCreated(false))

	exists, err := c.EnclaveExists(ctx)
	require.NoError(t, err)
	require.False(t, exists)

	require.NoError(t, c.CreateEnclave(ctx))
	exists, err = c.EnclaveExists(ctx)
	require.NoError(t, err)
	require.True(t, exists)

	require.NoError(t, c.StartPackage(ctx))
	running, err := c.IsPackageRunning(ctx)
	require.NoError(t, err)
	require.True(t, running)

	require.NoError(t, c.DestroyEnclave(ctx))
	exists, err = c.EnclaveExists(ctx)
	require.NoError(t, err)
	require.False(t, exists)
	running, err = c.IsPackageRunning(ctx)
	require.NoError(t, err)
	require.False(t, running)
}

func TestClient_ErrorInjection(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	tests := []struct {
		name   string
		client *fake.Client
		action func(*fake.Client) error
	}{
		{
			name: "CreateEnclave",
			client: fake.NewClient("test",
				fake.WithCreated(false),
				fake.WithCreateEnclaveError(errors.New("create failed")),
			),
			action: func(c *fake.Client) error { return c.CreateEnclave(ctx) },
		},
		{
			name: "DestroyEnclave",
			client: fake.NewClient("test",
				fake.WithDestroyEnclaveError(errors.New("destroy failed")),
			),
			action: func(c *fake.Client) error { return c.DestroyEnclave(ctx) },
		},
		{
			name: "StartPackage",
			client: fake.NewClient("test",
				fake.WithStartPackageError(errors.New("start failed")),
			),
			action: func(c *fake.Client) error { return c.StartPackage(ctx) },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.action(tt.client)
			require.Error(t, err)
		})
	}
}
