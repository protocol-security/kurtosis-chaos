package session

import (
	"time"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"

	"github.com/protocol-security/kurtosis-chaos/health"
	"github.com/protocol-security/kurtosis-chaos/value"
)

// Report is the outcome of a single experiment run.
type Report struct {
	StartTime           time.Time             `json:"start-time"`
	Duration            value.Duration        `json:"duration"`
	Workflow            *v1alpha1.Workflow    `json:"workflow,omitempty"`
	PreInjectionReport  *health.MonitorReport `json:"pre-injection-monitor-report,omitempty"`
	PostInjectionReport *health.MonitorReport `json:"post-injection-monitor-report,omitempty"`
	Passed              bool                  `json:"passed"`
}

func (r Report) passed() bool {
	if r.PreInjectionReport == nil || r.PostInjectionReport == nil || r.Workflow == nil {
		return false
	}
	if !r.PreInjectionReport.Passed || !r.PostInjectionReport.Passed {
		return false
	}

	wfScheduled := corev1.ConditionFalse
	wfAccomplished := corev1.ConditionFalse
	for _, condition := range r.Workflow.Status.Conditions {
		if condition.Type == v1alpha1.WorkflowConditionScheduled {
			wfScheduled = condition.Status
		}
		if condition.Type == v1alpha1.WorkflowConditionAccomplished {
			wfAccomplished = condition.Status
		}
	}
	return wfScheduled == corev1.ConditionTrue && wfAccomplished == corev1.ConditionTrue
}

func (r *Report) end() {
	r.Duration = value.NewDuration(time.Since(r.StartTime))
	r.Passed = r.passed()
}
