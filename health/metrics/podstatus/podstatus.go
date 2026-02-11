package podstatus

import (
	"context"
	"errors"
	"time"

	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/protocol-security/kurtosis-chaos/health"
	"github.com/protocol-security/kurtosis-chaos/logging"
	"github.com/protocol-security/kurtosis-chaos/registry"
	"github.com/protocol-security/kurtosis-chaos/runtime"
	"github.com/protocol-security/kurtosis-chaos/value"
)

// ErrNoServicesFound is returned when no Kurtosis services are found.
var ErrNoServicesFound = errors.New("no kurtosis services found")

const (
	MetricName        = "pod-status"
	metricDescription = "checks that all pods referenced by kurtosis are running"

	defaultDeadline      = 1 * time.Minute
	defaultRetryInterval = 15 * time.Second
)

// Config defines the configuration for the pod status health metric.
type Config struct {
	Deadline      value.Duration `json:"deadline"`
	RetryInterval value.Duration `json:"retry-interval"`
}

func defaultConfig() Config {
	return Config{
		Deadline:      value.NewDuration(defaultDeadline),
		RetryInterval: value.NewDuration(defaultRetryInterval),
	}
}

// Report contains the status of all pods checked by the pod-status metric.
type Report struct {
	PodStatus map[string]corev1.PodPhase `json:"pod-status"`
}

// PodServiceProvider is the subset of runtime.Reader needed by the pod-status metric.
type PodServiceProvider interface {
	runtime.ServiceLister
	runtime.PodReader
}

// CheckPodStatuses ensures that all of the pods referenced by the kurtosis environment are running
func CheckPodStatuses(ctx context.Context, psp PodServiceProvider) (bool, any, error) {
	log := logging.G(ctx)
	log.Trace("fetching expected services")
	expectedServices, err := psp.GetServiceNames(ctx)
	if err != nil {
		return false, nil, err
	}

	log.WithField("count", len(expectedServices)).Trace("fetched expected services")
	if len(expectedServices) == 0 {
		return false, nil, ErrNoServicesFound
	}

	podStats := Report{PodStatus: make(map[string]corev1.PodPhase)}
	passed := true

	for _, serviceName := range expectedServices {
		podName := string(serviceName)
		podLog := log.WithField(logging.PodKey, podName)

		podLog.Trace("checking pod status")
		podStats.PodStatus[podName] = corev1.PodUnknown
		pod, podErr := psp.GetPod(ctx, podName, metav1.GetOptions{})
		if podErr != nil {
			if k8serrors.IsNotFound(podErr) || k8serrors.IsGone(podErr) {
				podLog.Warn("pod not found, likely crashed")
				passed = false
				podStats.PodStatus[podName] = corev1.PodFailed
				continue
			}
			return false, nil, podErr
		}
		podStats.PodStatus[podName] = pod.Status.Phase
		if pod.Status.Phase != corev1.PodRunning {
			passed = false
		}
	}

	return passed, podStats, nil
}

// NewMetric creates a pod-status Metric from the given config.
func NewMetric(cfg Config) (health.Metric, error) {
	spec := health.MetricSpec{
		Name:          MetricName,
		Description:   metricDescription,
		Deadline:      cfg.Deadline.Sample(),
		RetryInterval: cfg.RetryInterval.Sample(),
	}

	check := func(ctx context.Context, rt runtime.Reader) (bool, any, error) {
		ctx = logging.WithLogger(ctx, logging.G(ctx).WithField(logging.MetricKey, MetricName))
		return CheckPodStatuses(ctx, rt)
	}

	return health.NewMetric(check, spec), nil
}

func init() {
	health.MustRegister(
		registry.Info{
			Name:        MetricName,
			Description: metricDescription,
			Tags: []string{
				health.PreInjectionTag,
				health.PostInjectionTag,
				health.DefaultTag,
			},
		},
		defaultConfig,
		NewMetric,
	)
}
