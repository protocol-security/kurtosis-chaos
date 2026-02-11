// Package main demonstrates how to implement and register a custom health metric.
//
// A health metric needs three things:
//   - A [health.CheckFunc] that performs a single check attempt
//   - A Config struct for user-facing knobs (deserialized from JSON by the registry)
//   - An init() that registers the metric with the health registry
//
// The metric in this example checks that no pod has restarted more than a configured
// threshold, returning a per-pod restart count as the diagnostic value.
package main

import (
	"context"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/protocol-security/kurtosis-chaos/health"
	"github.com/protocol-security/kurtosis-chaos/logging"
	"github.com/protocol-security/kurtosis-chaos/registry"
	"github.com/protocol-security/kurtosis-chaos/runtime"
)

const (
	metricName        = "restart-count"
	metricDescription = "checks that no pod has exceeded the restart threshold"

	defaultDeadline            = 1 * time.Minute
	defaultRetryInterval       = 10 * time.Second
	defaultMaxRestarts   int32 = 3
)

// Config is deserialized from JSON when the metric is built from the registry.
type Config struct {
	Deadline      time.Duration `json:"deadline"`
	RetryInterval time.Duration `json:"retry-interval"`
	MaxRestarts   int32         `json:"max-restarts"`
}

// defaultConfig returns the baseline config. The registry calls this before unmarshaling
// user JSON on top, so any fields the user omits keep their defaults.
func defaultConfig() Config {
	return Config{
		Deadline:      defaultDeadline,
		RetryInterval: defaultRetryInterval,
		MaxRestarts:   defaultMaxRestarts,
	}
}

// Report is returned as the diagnostic value from each check attempt.
type Report map[string]int32

func checkRestarts(ctx context.Context, rt runtime.Reader, maxRestarts int32) (bool, any, error) {
	log := logging.G(ctx)

	services, err := rt.GetServiceNames(ctx)
	if err != nil {
		return false, nil, err
	}

	report := make(Report, len(services))
	passed := true

	for _, svc := range services {
		name := string(svc)
		pod, podErr := rt.GetPod(ctx, name, metav1.GetOptions{})
		if podErr != nil {
			return false, nil, podErr
		}

		restarts := totalRestarts(pod)
		report[name] = restarts

		if restarts > maxRestarts {
			log.WithField(logging.PodKey, name).WithField("restarts", restarts).
				Warn("pod exceeded restart threshold")
			passed = false
		}
	}

	return passed, report, nil
}

func totalRestarts(pod *corev1.Pod) int32 {
	var total int32
	for i := range pod.Status.ContainerStatuses {
		total += pod.Status.ContainerStatuses[i].RestartCount
	}
	return total
}

// newMetric builds the metric from a registry Config.
func newMetric(cfg Config) (health.Metric, error) {
	check := func(ctx context.Context, rt runtime.Reader) (bool, any, error) {
		return checkRestarts(ctx, rt, cfg.MaxRestarts)
	}

	spec := health.MetricSpec{
		Name:          metricName,
		Description:   metricDescription,
		Deadline:      cfg.Deadline,
		RetryInterval: cfg.RetryInterval,
	}

	return health.NewMetric(check, spec), nil
}

func init() {
	health.MustRegister(
		registry.Info{
			Name:        metricName,
			Description: metricDescription,
			Tags:        []string{health.PostInjectionTag},
		},
		defaultConfig,
		newMetric,
	)
}

func main() {}
