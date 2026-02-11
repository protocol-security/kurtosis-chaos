package health

import (
	"context"
	"sync"
	"time"

	"github.com/protocol-security/kurtosis-chaos/logging"
	"github.com/protocol-security/kurtosis-chaos/registry"
	"github.com/protocol-security/kurtosis-chaos/runtime"
)

// Monitor executes a set of metrics concurrently and returns an aggregate report.
type Monitor interface {
	Run(ctx context.Context, rt runtime.Reader) MonitorReport
}

type MonitorConfig struct {
	registry.BuildConfig `json:",inline"`
}

// MonitorReport is the aggregate outcome of running all metrics.
type MonitorReport struct {
	StartTime     time.Time      `json:"start-time"`
	EndTime       time.Time      `json:"end-time"`
	Passed        bool           `json:"passed"`
	MetricResults []MetricResult `json:"metric-results,omitempty"`
}

type monitor struct {
	metrics []Metric
}

// NewMonitor creates a new Monitor with the provided metrics.
func NewMonitor(metrics []Metric) Monitor {
	return &monitor{metrics: metrics}
}

func (m *monitor) Run(ctx context.Context, rt runtime.Reader) MonitorReport {
	log := logging.G(ctx).WithField(logging.ModuleKey, "health-monitor")
	return RunMetrics(logging.WithLogger(ctx, log), m.metrics, rt)
}

// RunMetrics runs all metrics concurrently and blocks until every metric completes or times out.
func RunMetrics(ctx context.Context, metrics []Metric, rt runtime.Reader) MonitorReport {
	log := logging.G(ctx).WithField(logging.MethodKey, "Run")

	report := MonitorReport{
		StartTime:     time.Now(),
		Passed:        true,
		MetricResults: []MetricResult{},
	}

	wg := sync.WaitGroup{}
	resultChan := make(chan MetricResult, len(metrics))
	for _, metric := range metrics {
		wg.Add(1)
		go func(m Metric) {
			defer wg.Done()
			resultChan <- m.Check(ctx, rt)
		}(metric)
	}

	wg.Wait()
	close(resultChan)
	for result := range resultChan {
		if !result.Passed {
			report.Passed = false
		}
		report.MetricResults = append(report.MetricResults, result)
	}

	report.EndTime = time.Now()
	log.WithField("passed", report.Passed).
		WithField(logging.DurationKey, report.EndTime.Sub(report.StartTime)).
		Debug("health check completed")
	return report
}
