package kurtosis

import (
	"context"
	"fmt"
	"sync"

	kenclaves "github.com/kurtosis-tech/kurtosis/api/golang/core/lib/enclaves"
	kcontext "github.com/kurtosis-tech/kurtosis/api/golang/engine/lib/kurtosis_context"
)

var globalEngine = &Engine{}

// Engine holds the shared connection to the Kurtosis engine. The connection is established
// lazily on first use via [sync.Once], so importing the package does not require a running engine.
type Engine struct {
	kurtosisContext *kcontext.KurtosisContext
	once            sync.Once
	connectErr      error
}

// connect establishes the connection to the local Kurtosis engine on first call.
func (e *Engine) connect() error {
	e.once.Do(func() {
		kctx, err := kcontext.NewKurtosisContextFromLocalEngine()
		if err != nil {
			e.connectErr = fmt.Errorf("connecting to kurtosis engine: %w", err)
			return
		}
		e.kurtosisContext = kctx
	})
	return e.connectErr
}

// NewEngine returns the singleton Engine instance.
func NewEngine() *Engine {
	return globalEngine
}

// CreateEnclave creates a new enclave with the given name.
func (e *Engine) CreateEnclave(ctx context.Context, name string) (*kenclaves.EnclaveContext, error) {
	if err := e.connect(); err != nil {
		return nil, err
	}
	eCtx, err := e.kurtosisContext.CreateEnclave(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("creating enclave %q: %w", name, err)
	}
	return eCtx, nil
}

// DestroyEnclave destroys the enclave with the given name.
func (e *Engine) DestroyEnclave(ctx context.Context, name string) error {
	if err := e.connect(); err != nil {
		return err
	}
	if err := e.kurtosisContext.DestroyEnclave(ctx, name); err != nil {
		return fmt.Errorf("destroying enclave %q: %w", name, err)
	}
	return nil
}

// GetEnclaveContext returns the EnclaveContext for the named enclave.
func (e *Engine) GetEnclaveContext(
	ctx context.Context,
	name string,
) (*kenclaves.EnclaveContext, error) {
	if err := e.connect(); err != nil {
		return nil, err
	}
	eCtx, err := e.kurtosisContext.GetEnclaveContext(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("getting enclave context %q: %w", name, err)
	}
	return eCtx, nil
}

// EnclaveExists checks whether an enclave with the given name exists.
func (e *Engine) EnclaveExists(ctx context.Context, name string) (bool, error) {
	if err := e.connect(); err != nil {
		return false, err
	}
	enclaves, err := e.kurtosisContext.GetEnclaves(ctx)
	if err != nil {
		return false, fmt.Errorf("fetching enclaves: %w", err)
	}
	_, ok := enclaves.GetEnclavesByName()[name]
	return ok, nil
}
