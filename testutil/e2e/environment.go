package e2e

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	k8sruntime "k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	k8sclient "sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/protocol-security/kurtosis-chaos/chaos"
	"github.com/protocol-security/kurtosis-chaos/internal/client"
	"github.com/protocol-security/kurtosis-chaos/internal/injector"
	"github.com/protocol-security/kurtosis-chaos/kurtosis"
	"github.com/protocol-security/kurtosis-chaos/logging"
	"github.com/protocol-security/kurtosis-chaos/runtime"
	"github.com/protocol-security/kurtosis-chaos/testutil"

	"github.com/sirupsen/logrus"
)

const defaultTimeout = 10 * time.Minute

// TestEnvironment provides a unified e2e test context with enclave lifecycle,
// runtime access, and non-blocking chaos injection.
type TestEnvironment struct {
	ctx     context.Context
	reader  runtime.Reader
	kClient kurtosis.Client
	restCfg *rest.Config
	inj     injector.Injector

	mu           sync.Mutex
	activeHandle *ChaosHandle
}

// EnvironmentOption configures a [TestEnvironment].
type EnvironmentOption func(*environmentOptions)

type environmentOptions struct {
	timeout      time.Duration
	logLevel     logrus.Level
	startPackage bool
	pollInterval time.Duration
}

// WithTimeout overrides the default 10-minute test timeout.
func WithTimeout(d time.Duration) EnvironmentOption {
	return func(o *environmentOptions) { o.timeout = d }
}

// WithLogLevel overrides the default debug log level.
func WithLogLevel(lvl logrus.Level) EnvironmentOption {
	return func(o *environmentOptions) { o.logLevel = lvl }
}

// WithStartPackage causes [NewTestEnvironment] to start the Starlark package
// after creating the enclave.
func WithStartPackage() EnvironmentOption {
	return func(o *environmentOptions) { o.startPackage = true }
}

// WithPollInterval overrides the injector's default 5-second poll interval.
func WithPollInterval(d time.Duration) EnvironmentOption {
	return func(o *environmentOptions) { o.pollInterval = d }
}

// NewTestEnvironment creates a fully-wired e2e test environment. It creates a
// Kurtosis enclave, sets up a [runtime.Reader], and prepares a chaos injector.
// Enclave destruction and chaos abort are registered via t.Cleanup.
func NewTestEnvironment(t *testing.T, cfg testutil.E2EConfig, opts ...EnvironmentOption) *TestEnvironment {
	t.Helper()

	o := environmentOptions{timeout: defaultTimeout, logLevel: logrus.DebugLevel}
	for _, opt := range opts {
		opt(&o)
	}

	// Context with timeout + structured logging.
	ctx, cancel := context.WithTimeout(context.Background(), o.timeout)
	t.Cleanup(cancel)

	logger, err := logging.CreateNewLogger(logging.WithLogLevel(o.logLevel))
	if err != nil {
		t.Fatalf("e2e: creating logger: %v", err)
	}
	ctx = logging.WithLogger(ctx, logger.WithField("test", t.Name()))
	log := logging.G(ctx).WithField(logging.EnclaveKey, cfg.EnclaveName)

	// Kurtosis enclave creation + cleanup.
	log.Info("creating kurtosis enclave")
	kClient, err := kurtosis.NewClientFromConfig(ctx, cfg.EnclaveName, cfg.Config)
	if err != nil {
		t.Fatalf("e2e: creating kurtosis client: %v", err)
	}
	t.Cleanup(func() {
		log.Info("destroying kurtosis enclave")
		if dErr := kClient.DestroyEnclave(ctx); dErr != nil {
			log.WithError(dErr).Warn("failed to destroy enclave during cleanup")
		}
	})

	if o.startPackage {
		log.Info("starting starlark package")
		if err := kClient.StartPackage(ctx); err != nil {
			t.Fatalf("e2e: starting package: %v", err)
		}
	}

	// Runtime reader from kubeconfig.
	configPath := client.ResolveConfigPath("")
	restCfg, err := clientcmd.BuildConfigFromFlags("", configPath)
	if err != nil {
		t.Fatalf("e2e: building kubeconfig: %v", err)
	}

	rt, err := runtime.NewReaderFromConfig(cfg.EnclaveName, restCfg)
	if err != nil {
		t.Fatalf("e2e: creating runtime reader: %v", err)
	}

	// Chaos Mesh client + injector. Use a copy of the REST config so the chaos
	// client gets its own rate limiter (client-go mutates config.RateLimiter
	// in place on first use).
	chaosCfg := rest.CopyConfig(restCfg)
	scheme := k8sruntime.NewScheme()
	if err := v1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("e2e: adding chaos mesh scheme: %v", err)
	}
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("e2e: adding core scheme: %v", err)
	}

	k8sClient, err := k8sclient.New(chaosCfg, k8sclient.Options{Scheme: scheme})
	if err != nil {
		t.Fatalf("e2e: creating k8s client: %v", err)
	}

	chaosClient := client.NewClient(k8sClient)
	var injOpts []injector.Option
	if o.pollInterval > 0 {
		injOpts = append(injOpts, injector.WithPollInterval(o.pollInterval))
	}
	inj := injector.NewPollingInjector(chaosClient, injOpts...)

	env := &TestEnvironment{
		ctx:     ctx,
		reader:  rt,
		kClient: kClient,
		restCfg: restCfg,
		inj:     inj,
	}

	// Register chaos abort cleanup (runs before enclave destroy due to LIFO).
	t.Cleanup(func() {
		env.mu.Lock()
		h := env.activeHandle
		env.mu.Unlock()
		if h != nil {
			select {
			case <-h.Done():
			default:
				h.Abort()
				<-h.Done()
			}
		}
	})

	return env
}

// Ctx returns the context with timeout and logger attached.
func (e *TestEnvironment) Ctx() context.Context { return e.ctx }

// Reader returns the [runtime.Reader] for querying enclave state.
func (e *TestEnvironment) Reader() runtime.Reader { return e.reader }

// KurtosisClient returns the [kurtosis.Client] for enclave operations.
func (e *TestEnvironment) KurtosisClient() kurtosis.Client { return e.kClient }

// RestConfig returns the Kubernetes REST config.
func (e *TestEnvironment) RestConfig() *rest.Config { return e.restCfg }

// Inject generates a chaos workflow and submits it to the cluster without
// blocking. The returned [ChaosHandle] can be used to wait for completion
// or abort the workflow. Only one injection may be active at a time.
func (e *TestEnvironment) Inject(ctx context.Context, gen chaos.WorkflowGenerator) (*ChaosHandle, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.activeHandle != nil {
		select {
		case <-e.activeHandle.Done():
			// previous injection finished
		default:
			return nil, fmt.Errorf("a chaos injection is already active; wait for it or abort before injecting again")
		}
	}

	wf, err := gen.Generate(ctx, e.reader)
	if err != nil {
		return nil, fmt.Errorf("generating workflow: %w", err)
	}

	injCtx, injCancel := context.WithCancel(ctx)
	h := &ChaosHandle{
		done:   make(chan struct{}),
		cancel: injCancel,
	}

	go func() {
		defer close(h.done)
		resultWf, injErr := e.inj.Inject(injCtx, wf)
		h.mu.Lock()
		h.wf = resultWf
		h.err = injErr
		h.mu.Unlock()
	}()

	e.activeHandle = h
	return h, nil
}
