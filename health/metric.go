package health

import (
	"context"
	"errors"
	"time"

	k8sjson "k8s.io/apimachinery/pkg/util/json"

	"github.com/protocol-security/kurtosis-chaos/logging"
	"github.com/protocol-security/kurtosis-chaos/runtime"
)

// Metric is a single named health check with deadline and retry semantics.
type Metric interface {
	Check(ctx context.Context, rt runtime.Reader) MetricResult
	Spec() MetricSpec
}

// CheckFunc is the signature for a single health check attempt. Return passed=true when the
// check succeeds, an optional diagnostic value, and a non-nil error only for fatal failures
// that should stop retrying.
type CheckFunc func(ctx context.Context, rt runtime.Reader) (passed bool, value any, err error)

// funcMetric wraps a CheckFunc with MetricSpec to provide deadline and retry logic.
type funcMetric struct {
	MetricSpec
	fn CheckFunc
}

func (f funcMetric) Check(ctx context.Context, rt runtime.Reader) (result MetricResult) {
	log := logging.G(ctx).WithField(logging.MetricKey, f.Name)

	result = MetricResult{
		Name:        f.Name,
		Description: f.Description,
		StartTime:   time.Now(),
	}

	defer func() {
		result.EndTime = time.Now()
		log.WithField("attempts", result.Attempts).
			WithField("passed", result.Passed).
			Debug("metric completed")
	}()

	deadlineCtx, deadlineCancel := context.WithTimeout(ctx, f.Deadline)
	defer deadlineCancel()

	timer := time.NewTimer(0)
	defer timer.Stop()

	for {
		select {
		case <-deadlineCtx.Done():
			return result
		case <-timer.C:
			result.Attempts++
			passed, value, err := f.fn(deadlineCtx, rt)
			result.Passed = passed
			result.Value = value

			if err != nil {
				result.Errors = append(result.Errors, err)
				return result
			}

			if passed {
				return result
			}

			timer.Reset(f.RetryInterval)
		}
	}
}

// NewMetric creates a Metric from a check function and spec. The returned metric handles
// deadline enforcement and retry logic — the check function only needs to perform a single
// check attempt.
func NewMetric(fn CheckFunc, spec MetricSpec) Metric {
	return &funcMetric{
		MetricSpec: spec,
		fn:         fn,
	}
}

// MetricSpec describes a metric's identity and timing configuration.
type MetricSpec struct {
	Name          string        `json:"name"`
	Description   string        `json:"description"`
	Deadline      time.Duration `json:"deadline"`
	RetryInterval time.Duration `json:"retry-interval"`
}

// Spec returns the spec itself.
func (s MetricSpec) Spec() MetricSpec {
	return s
}

// MetricResult is the outcome of running a single metric.
type MetricResult struct {
	Name        string    `json:"name"`
	Description string    `json:"description"`
	StartTime   time.Time `json:"start-time"`
	EndTime     time.Time `json:"end-time"`
	Attempts    int       `json:"attempts"`
	Passed      bool      `json:"passed"`
	Value       any       `json:"value,omitempty"`
	Errors      []error   `json:"-"`
}

// MarshalJSON converts errors to strings for JSON output.
//
//nolint:gocritic // value receiver required for json.Marshal on []MetricResult
func (r MetricResult) MarshalJSON() ([]byte, error) {
	type Alias MetricResult
	aux := struct {
		Alias
		Errors []string `json:"errors,omitempty"`
	}{
		Alias: Alias(r),
	}
	for _, err := range r.Errors {
		if err != nil {
			aux.Errors = append(aux.Errors, err.Error())
		}
	}
	return k8sjson.Marshal(aux)
}

// UnmarshalJSON converts error strings back to errors.
func (r *MetricResult) UnmarshalJSON(data []byte) error {
	type Alias MetricResult
	aux := struct {
		Alias
		Errors []string `json:"errors,omitempty"`
	}{}
	if err := k8sjson.Unmarshal(data, &aux); err != nil {
		return err
	}
	*r = MetricResult(aux.Alias)
	for _, s := range aux.Errors {
		r.Errors = append(r.Errors, errors.New(s))
	}
	return nil
}
