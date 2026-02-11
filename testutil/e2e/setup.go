//go:build e2e

package e2e

import (
	"fmt"
	"testing"

	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/protocol-security/kurtosis-chaos/internal/client"
	"github.com/protocol-security/kurtosis-chaos/kurtosis"
	"github.com/protocol-security/kurtosis-chaos/logging"
	"github.com/protocol-security/kurtosis-chaos/runtime"
	"github.com/protocol-security/kurtosis-chaos/testutil"
)

// SetupOption configures [SetupKurtosisClient] behavior.
type SetupOption func(*setupOptions)

type setupOptions struct {
	startPackage bool
}

// WithStartPackage causes [SetupKurtosisClient] to start the Starlark package after creating
// the enclave.
func WithStartPackage() SetupOption {
	return func(o *setupOptions) { o.startPackage = true }
}

// SetupKurtosisClient creates a [kurtosis.Client] from the [testutil.E2EConfig], registers
// enclave destruction via t.Cleanup, and optionally starts the Starlark package.
func SetupKurtosisClient(
	t *testing.T,
	ec *E2EContext,
	cfg testutil.E2EConfig,
	opts ...SetupOption,
) (kurtosis.Client, error) {
	t.Helper()
	var o setupOptions
	for _, opt := range opts {
		opt(&o)
	}

	ctx := ec.Ctx()
	log := logging.G(ctx).WithField(logging.EnclaveKey, cfg.EnclaveName)

	log.Info("creating kurtosis enclave")
	kc, err := kurtosis.NewClientFromConfig(ctx, cfg.EnclaveName, cfg.Config)
	if err != nil {
		return nil, fmt.Errorf("creating kurtosis client: %w", err)
	}
	t.Cleanup(func() {
		log.Info("destroying kurtosis enclave")
		if dErr := kc.DestroyEnclave(ctx); dErr != nil {
			log.WithError(dErr).Warn("failed to destroy enclave during cleanup")
		}
	})

	if o.startPackage {
		log.Info("starting starlark package")
		if err := kc.StartPackage(ctx); err != nil {
			return kc, fmt.Errorf("starting package: %w", err)
		}
	}

	return kc, nil
}

// SetupRuntime creates a [runtime.Reader] from the default kubeconfig. The second return value
// is the *rest.Config for tests that need raw Kubernetes client access.
func SetupRuntime(t *testing.T, enclaveName string) (runtime.Reader, *rest.Config, error) {
	t.Helper()
	configPath := client.ResolveConfigPath("")
	restCfg, err := clientcmd.BuildConfigFromFlags("", configPath)
	if err != nil {
		return nil, nil, fmt.Errorf("building kubeconfig: %w", err)
	}

	rt, err := runtime.NewReaderFromConfig(enclaveName, restCfg)
	if err != nil {
		return nil, nil, fmt.Errorf("creating runtime reader: %w", err)
	}

	return rt, restCfg, nil
}
