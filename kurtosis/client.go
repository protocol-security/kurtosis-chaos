package kurtosis

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sirupsen/logrus"

	kcoreapi "github.com/kurtosis-tech/kurtosis/api/golang/core/kurtosis_core_rpc_api_bindings"
	kenclaves "github.com/kurtosis-tech/kurtosis/api/golang/core/lib/enclaves"
	"github.com/kurtosis-tech/kurtosis/api/golang/core/lib/services"
	"github.com/kurtosis-tech/kurtosis/api/golang/core/lib/starlark_run_config"
	"github.com/kurtosis-tech/stacktrace"
	"google.golang.org/grpc/status"
	"k8s.io/apimachinery/pkg/util/wait"

	"github.com/protocol-security/kurtosis-chaos/logging"
)

var (
	ErrEnclaveDoesNotExist     = errors.New("enclave does not exist")
	ErrEnclaveAlreadyExists    = errors.New("enclave already exists")
	ErrPackageNotRunning       = errors.New("package is not running")
	ErrPackageAlreadyRunning   = errors.New("package already running")
	ErrPackageDeploymentFailed = errors.New("kurtosis deployment failed")
	ErrStarlarkExecutionFailed = errors.New("starlark execution failed")
)

const (
	defaultParallelism       = int32(4)
	defaultImageDownloadMode = kcoreapi.ImageDownloadMode_missing
)

// createEnclaveBackoff is the retry schedule when enclave creation fails because the
// Kubernetes namespace is still being deleted. Fixed 15s intervals, ~2m total.
var createEnclaveBackoff = wait.Backoff{
	Duration: 15 * time.Second,
	Factor:   1.0,
	Steps:    8,
	Jitter:   0.1,
}

// enclaveClient implements Client, providing scoped access to a single Kurtosis enclave.
type enclaveClient struct {
	engine            *Engine
	enclaveName       string
	namespace         string
	packageID         string
	packageConfig     string
	parallel          bool
	parallelism       int32
	imageDownloadMode kcoreapi.ImageDownloadMode
	enclaveCtx        *kenclaves.EnclaveContext
}

// NewClient creates a Client scoped to the named enclave. It creates an empty enclave with
// retry logic for namespace conflicts. Uses the global Engine by default.
func NewClient(ctx context.Context, enclaveName string, opts ...ClientOption) (Client, error) {
	c := &enclaveClient{
		enclaveName:       enclaveName,
		namespace:         "kt-" + enclaveName,
		parallelism:       defaultParallelism,
		imageDownloadMode: defaultImageDownloadMode,
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.engine == nil {
		c.engine = NewEngine()
	}
	if err := c.createEnclave(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

// NewClientFromConfig creates a Client from a Config.
func NewClientFromConfig(ctx context.Context, enclaveName string, cfg Config) (Client, error) {
	return NewClient(ctx, enclaveName,
		WithPackageID(cfg.PackageID),
		WithPackageConfig(cfg.PackageConfig),
		WithParallel(cfg.Parallel),
		WithParallelism(cfg.Parallelism),
		WithImageDownloadMode(cfg.ImageDownloadMode),
	)
}

// NewReader creates a Reader for an existing enclave. Returns an error if the
// enclave does not exist or no package is running.
func NewReader(enclaveName string) Reader {
	return &enclaveClient{
		engine:      NewEngine(),
		enclaveName: enclaveName,
		namespace:   "kt-" + enclaveName,
	}
}

// EnclaveName returns the enclave name this client is scoped to.
func (c *enclaveClient) EnclaveName() string { return c.enclaveName }

// Namespace returns the Kubernetes namespace for this enclave.
func (c *enclaveClient) Namespace() string { return c.namespace }

// createEnclave creates the enclave via the Engine. Retries with backoff if the Kubernetes
// namespace is still terminating from a prior deletion.
func (c *enclaveClient) createEnclave(ctx context.Context) error {
	log := logging.G(ctx).WithField(logging.EnclaveKey, c.enclaveName)
	log.Debug("creating enclave")

	var eCtx *kenclaves.EnclaveContext
	err := wait.ExponentialBackoffWithContext(ctx, createEnclaveBackoff,
		func(ctx context.Context) (bool, error) {
			var createErr error
			eCtx, createErr = c.engine.CreateEnclave(ctx, c.enclaveName)
			if createErr == nil {
				return true, nil
			}
			if IsNamespaceBeingDeleted(createErr, c.enclaveName) {
				log.Debug("namespace still terminating, retrying")
				return false, nil
			}
			return false, createErr
		},
	)
	if err != nil {
		return err
	}
	c.enclaveCtx = eCtx
	log.Info("enclave created")
	return nil
}

// IsNamespaceBeingDeleted reports whether a Kurtosis CreateEnclave error indicates the
// Kubernetes namespace is still terminating from a prior deletion. It walks the Go
// error chain to find the stacktrace layer, then extracts the gRPC status message.
func IsNamespaceBeingDeleted(err error, enclaveName string) bool {
	target := fmt.Sprintf(
		"object is being deleted: namespaces \"kt-%s\" already exists",
		enclaveName,
	)
	// Walk past any fmt.Errorf wrappers to reach the stacktrace error, then
	// use stacktrace.RootCause to extract the underlying gRPC status.
	for unwrapped := err; unwrapped != nil; unwrapped = errors.Unwrap(unwrapped) {
		root := stacktrace.RootCause(unwrapped)
		st, ok := status.FromError(root)
		if !ok {
			continue
		}
		return strings.Contains(st.Message(), target)
	}
	return false
}

// DestroyEnclave destroys the enclave via the Engine.
func (c *enclaveClient) DestroyEnclave(ctx context.Context) error {
	log := logging.G(ctx).WithField(logging.EnclaveKey, c.enclaveName)
	if err := c.engine.DestroyEnclave(ctx, c.enclaveName); err != nil {
		return err
	}
	c.enclaveCtx = nil
	log.Info("enclave destroyed")
	return nil
}

// StartPackage executes the configured Starlark package inside the enclave.
func (c *enclaveClient) StartPackage(ctx context.Context) error {
	log := logging.G(ctx).WithField(logging.EnclaveKey, c.enclaveName)
	log.WithField("package", c.packageID).Info("starting package")

	eCtx, err := c.getEnclaveContext(ctx)
	if err != nil {
		return err
	}

	cfg := starlark_run_config.NewRunStarlarkConfig(
		starlark_run_config.WithSerializedParams(c.packageConfig),
		starlark_run_config.WithParallel(c.parallel),
		starlark_run_config.WithParallelism(c.parallelism),
		starlark_run_config.WithImageDownloadMode(c.imageDownloadMode),
	)

	var ch chan *kcoreapi.StarlarkRunResponseLine
	if strings.HasPrefix(c.packageID, "github.com") {
		ch, _, err = eCtx.RunStarlarkRemotePackage(ctx, c.packageID, cfg)
	} else {
		ch, _, err = eCtx.RunStarlarkPackage(ctx, c.packageID, cfg)
	}
	if err != nil {
		return fmt.Errorf("running starlark package: %w", err)
	}

	for line := range ch {
		if inst := line.GetInstruction(); inst != nil {
			log.WithField("instruction", inst.GetExecutableInstruction()).
				Trace("executing instruction")
		}
		if prog := line.GetProgressInfo(); prog != nil {
			log.WithFields(logrus.Fields{
				"step":  prog.GetCurrentStepNumber(),
				"total": prog.GetTotalSteps(),
			}).Debug("package progress")
		}
		if res := line.GetInstructionResult(); res != nil {
			log.WithField("result", res.GetSerializedInstructionResult()).
				Trace("instruction completed")
		}
		if warn := line.GetWarning(); warn != nil {
			log.WithField("message", warn.GetWarningMessage()).Warn("starlark warning")
		}
		if info := line.GetInfo(); info != nil {
			log.WithField("message", info.GetInfoMessage()).Debug("starlark info")
		}
		if sErr := line.GetError(); sErr != nil {
			return fmt.Errorf("%s: %w", sErr.String(), ErrStarlarkExecutionFailed)
		}
		if fin := line.GetRunFinishedEvent(); fin != nil {
			if fin.GetIsRunSuccessful() {
				log.Info("package started")
				return nil
			}
			return fmt.Errorf("%s: %w", fin.GetSerializedOutput(), ErrPackageDeploymentFailed)
		}
	}
	return nil
}

// GetServiceNames returns all service names in the enclave.
func (c *enclaveClient) GetServiceNames(ctx context.Context) ([]services.ServiceName, error) {
	eCtx, err := c.getEnclaveContext(ctx)
	if err != nil {
		return nil, err
	}
	fetched, err := eCtx.GetServices()
	if err != nil {
		return nil, fmt.Errorf("fetching services: %w", err)
	}
	names := make([]services.ServiceName, 0, len(fetched))
	for svc := range fetched {
		names = append(names, svc)
	}
	return names, nil
}

// GetService returns a read-only wrapper for the named service.
func (c *enclaveClient) GetService(ctx context.Context, name string) (*Service, error) {
	eCtx, err := c.getEnclaveContext(ctx)
	if err != nil {
		return nil, err
	}
	svcCtx, err := eCtx.GetServiceContext(name)
	if err != nil {
		return nil, fmt.Errorf("getting service %q: %w", name, err)
	}
	return &Service{inner: svcCtx}, nil
}

// IsPackageRunning reports whether services are running in the enclave.
func (c *enclaveClient) IsPackageRunning(ctx context.Context) (bool, error) {
	exists, err := c.engine.EnclaveExists(ctx, c.enclaveName)
	if err != nil || !exists {
		return false, err
	}
	svc, err := c.GetServiceNames(ctx)
	if err != nil {
		return false, err
	}
	return len(svc) > 0, nil
}

// EnclaveExists checks whether the enclave exists in the engine.
func (c *enclaveClient) EnclaveExists(ctx context.Context) (bool, error) {
	return c.engine.EnclaveExists(ctx, c.enclaveName)
}

// getEnclaveContext returns the cached context or fetches from the Engine.
func (c *enclaveClient) getEnclaveContext(ctx context.Context) (*kenclaves.EnclaveContext, error) {
	if c.enclaveCtx != nil {
		return c.enclaveCtx, nil
	}
	eCtx, err := c.engine.GetEnclaveContext(ctx, c.enclaveName)
	if err != nil {
		return nil, err
	}
	c.enclaveCtx = eCtx
	return eCtx, nil
}
