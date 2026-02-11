package session

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	k8sruntime "k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
	k8sclient "sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/protocol-security/kurtosis-chaos/artifact"
	"github.com/protocol-security/kurtosis-chaos/health"
	"github.com/protocol-security/kurtosis-chaos/internal/client"
	"github.com/protocol-security/kurtosis-chaos/internal/injector"
	"github.com/protocol-security/kurtosis-chaos/internal/store"
	"github.com/protocol-security/kurtosis-chaos/kurtosis"
	"github.com/protocol-security/kurtosis-chaos/logging"
	"github.com/protocol-security/kurtosis-chaos/registry"
	"github.com/protocol-security/kurtosis-chaos/runtime"
)

// Config holds experiment configuration.
type Config struct {
	KurtosisConfig kurtosis.Config           `json:"kurtosis"`
	PreMonitor     registry.BuildConfig      `json:"pre-injection-monitor"`
	PostMonitor    registry.BuildConfig      `json:"post-injection-monitor"`
	Collectors     artifact.CollectorsConfig `json:"collectors"`
}

type options struct {
	kubeConfigPath        string
	chaosMeshNamespace    string
	skipVersionValidation bool
}

// Option configures a Client.
type Option func(*options)

// WithKubeConfigPath sets the path to the kubeconfig file.
func WithKubeConfigPath(path string) Option {
	return func(o *options) { o.kubeConfigPath = path }
}

// WithChaosMeshNamespace sets the namespace where Chaos Mesh is installed.
func WithChaosMeshNamespace(ns string) Option {
	return func(o *options) { o.chaosMeshNamespace = ns }
}

// WithSkipVersionValidation skips K8s and Chaos Mesh compatibility checks.
func WithSkipVersionValidation(skip bool) Option {
	return func(o *options) { o.skipVersionValidation = skip }
}

// Client connects to a K8s cluster and creates experiments.
type Client struct {
	chaosClient client.ChaosClient
	k8sReader   k8sclient.Reader
	clientset   kubernetes.Interface
	rootDir     string
}

// NewClient validates the K8s environment and returns a Client for creating experiments.
func NewClient(rootDirectory string, opts ...Option) (*Client, error) {
	o := options{chaosMeshNamespace: "chaos-mesh"}
	for _, opt := range opts {
		opt(&o)
	}

	kubeConfigPath := client.ResolveConfigPath(o.kubeConfigPath)
	config, err := clientcmd.BuildConfigFromFlags("", kubeConfigPath)
	if err != nil {
		return nil, fmt.Errorf("failed to build kubeconfig: %w", err)
	}

	scheme := k8sruntime.NewScheme()
	if err := v1alpha1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("adding chaos mesh scheme: %w", err)
	}
	if err := corev1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("adding core scheme: %w", err)
	}

	k8sClient, err := k8sclient.New(config, k8sclient.Options{Scheme: scheme})
	if err != nil {
		return nil, fmt.Errorf("creating k8s client: %w", err)
	}

	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("creating kubernetes clientset: %w", err)
	}

	if !o.skipVersionValidation {
		info, err := client.GatherInfo(context.Background(), clientset, o.chaosMeshNamespace)
		if err != nil {
			return nil, fmt.Errorf("gathering cluster info: %w", err)
		}
		if err := info.Validate(); err != nil {
			return nil, fmt.Errorf("cluster validation failed: %w", err)
		}
	}

	return &Client{
		chaosClient: client.NewClient(k8sClient),
		k8sReader:   k8sClient,
		clientset:   clientset,
		rootDir:     rootDirectory,
	}, nil
}

// NewExperiment constructs a fully-wired Experiment that owns the enclave lifecycle.
// It creates a new enclave on first run and destroys it during teardown.
func (c *Client) NewExperiment(
	name, enclaveName string, cfg Config,
) (*Experiment, error) {
	kClient, err := kurtosis.NewClientFromConfig(
		context.Background(), enclaveName, cfg.KurtosisConfig,
	)
	if err != nil {
		return nil, fmt.Errorf("creating the kurtosis client: %w", err)
	}
	return c.buildExperiment(name, enclaveName, cfg, kClient)
}

// AttachExperiment constructs an Experiment that attaches to an already-running enclave.
// Setup verifies the enclave exists and the package is running but does not start it.
// Teardown collects artifacts but does not destroy the enclave.
func (c *Client) AttachExperiment(name, enclaveName string, cfg Config) (*Experiment, error) {
	return c.buildExperiment(name, enclaveName, cfg, nil)
}

func (c *Client) buildExperiment(
	name, enclaveName string, cfg Config, kClient kurtosis.Client,
) (*Experiment, error) {
	clean := filepath.Clean(name)
	if clean == "." || clean == "" || strings.Contains(clean, "..") {
		return nil, fmt.Errorf("invalid experiment name: %s", name)
	}
	cleanEnclave := filepath.Clean(enclaveName)
	if cleanEnclave == "." || cleanEnclave == "" || strings.Contains(cleanEnclave, "..") {
		return nil, fmt.Errorf("invalid enclave name: %s", enclaveName)
	}
	targetDir := filepath.Join(c.rootDir, clean, cleanEnclave)

	rt := runtime.NewReader(enclaveName, c.k8sReader, c.clientset)
	inj := injector.NewPollingInjector(c.chaosClient)

	pre, post, err := buildMonitors(cfg.PreMonitor, cfg.PostMonitor)
	if err != nil {
		return nil, fmt.Errorf("building monitors: %w", err)
	}

	am, err := buildArtifactManager(targetDir, cfg.Collectors)
	if err != nil {
		return nil, fmt.Errorf("building artifact manager: %w", err)
	}

	return &Experiment{
		runtimeReader:    rt,
		workflowInjector: inj,
		kurtosisClient:   kClient,
		preMonitor:       pre,
		postMonitor:      post,
		artifactsManager: am,
	}, nil
}

func buildArtifactManager(
	path string, cfg artifact.CollectorsConfig,
) (*artifact.Manager, error) {
	sessionStore, err := store.NewDiskStore(path)
	if err != nil {
		return nil, fmt.Errorf("failed to create artifact store: %w", err)
	}

	reg := artifact.GetRegistry()
	collectors, err := registry.BuildElements(reg, cfg.BuildConfig, artifact.DefaultCollectorTag)
	if err != nil {
		return nil, fmt.Errorf("building artifact collectors: %w", err)
	}

	if len(collectors) == 0 {
		logging.L.Warn("no artifact collectors registered (did you import the collectors package?)")
	}

	return artifact.NewManager(sessionStore, collectors), nil
}

func buildMonitors(
	preCfg registry.BuildConfig,
	postCfg registry.BuildConfig,
) (health.Monitor, health.Monitor, error) {
	metricReg := health.GetMetricRegistry()

	preMetrics, err := registry.BuildElements(metricReg, preCfg, health.PreInjectionTag)
	if err != nil {
		return nil, nil, fmt.Errorf("building pre-injection monitor metrics: %w", err)
	}

	postMetrics, err := registry.BuildElements(metricReg, postCfg, health.PostInjectionTag)
	if err != nil {
		return nil, nil, fmt.Errorf("building post-injection monitor metrics: %w", err)
	}

	if len(preMetrics) == 0 {
		logging.L.Warn("no pre-injection health metrics registered (did you import the metrics package?)")
	}
	if len(postMetrics) == 0 {
		logging.L.Warn("no post-injection health metrics registered (did you import the metrics package?)")
	}

	pre := health.NewMonitor(slices.Collect(maps.Values(preMetrics)))
	post := health.NewMonitor(slices.Collect(maps.Values(postMetrics)))
	return pre, post, nil
}
