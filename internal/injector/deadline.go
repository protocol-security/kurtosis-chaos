package injector

import (
	"context"
	"fmt"
	"time"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"

	"github.com/protocol-security/kurtosis-chaos/chaos"
	"github.com/protocol-security/kurtosis-chaos/internal/client"
	"github.com/protocol-security/kurtosis-chaos/logging"
)

const defaultPollInterval = 5 * time.Second

// Option configures a pollingInjector.
type Option func(*pollingInjector)

// WithPollInterval sets the interval between status checks.
func WithPollInterval(d time.Duration) Option {
	return func(p *pollingInjector) { p.pollInterval = d }
}

// WithDeadlinePadding adds extra time to the calculated workflow deadline.
func WithDeadlinePadding(d time.Duration) Option {
	return func(p *pollingInjector) { p.deadlinePadding = d }
}

type pollingInjector struct {
	chaos           client.ChaosClient
	pollInterval    time.Duration
	deadlinePadding time.Duration
}

// NewPollingInjector creates an injector that submits a workflow, calculates its deadline as a hard
// upper bound, and polls for early completion or abort.
func NewPollingInjector(c client.ChaosClient, opts ...Option) Injector {
	p := &pollingInjector{chaos: c, pollInterval: defaultPollInterval}
	for _, o := range opts {
		o(p)
	}
	return p
}

const abortTimeout = 10 * time.Second

func (p *pollingInjector) Inject(ctx context.Context, wf *v1alpha1.Workflow) (*v1alpha1.Workflow, error) {
	log := logging.G(ctx).WithField(logging.WorkflowKey, wf.Name)
	ctx = logging.WithLogger(ctx, log)
	ns, name := wf.Namespace, wf.Name

	deadline, err := chaos.CalculateDeadline(wf.Spec.Templates, wf.Spec.Entry)
	if err != nil {
		return nil, fmt.Errorf("calculating workflow deadline: %w", err)
	}
	deadline += p.deadlinePadding

	log.WithField("deadline", deadline).Info("injecting workflow")
	if err := p.chaos.CreateWorkflow(ctx, wf); err != nil {
		return nil, fmt.Errorf("creating workflow: %w", err)
	}

	timer := time.NewTimer(deadline)
	defer timer.Stop()
	ticker := time.NewTicker(p.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			p.abortWorkflow(ctx, ns, name)
			return p.bestEffortGet(ctx, ns, name), fmt.Errorf("workflow interrupted: %w", ctx.Err())
		case <-timer.C:
			if ctx.Err() != nil {
				p.abortWorkflow(ctx, ns, name)
				return p.bestEffortGet(ctx, ns, name), fmt.Errorf("workflow interrupted: %w", ctx.Err())
			}
			log.Debug("workflow deadline reached")
			return p.chaos.GetWorkflow(ctx, ns, name)
		case <-ticker.C:
			if ctx.Err() != nil {
				p.abortWorkflow(ctx, ns, name)
				return p.bestEffortGet(ctx, ns, name), fmt.Errorf("workflow interrupted: %w", ctx.Err())
			}
			wf, err := p.chaos.GetWorkflow(ctx, ns, name)
			if err != nil {
				log.WithError(err).Warn("failed to poll workflow status")
				continue
			}
			switch client.ExtractStatus(wf).Phase {
			case client.PhaseAccomplished:
				log.Debug("workflow accomplished")
				return wf, nil
			case client.PhaseAborted:
				log.Warn("workflow aborted")
				return wf, ErrWorkflowAborted
			}
		}
	}
}

// bestEffortGet fetches the workflow using a detached context since the caller's context may
// already be cancelled. Returns nil if the fetch fails.
func (p *pollingInjector) bestEffortGet(ctx context.Context, ns, name string) *v1alpha1.Workflow {
	getCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), abortTimeout)
	defer cancel()
	wf, err := p.chaos.GetWorkflow(getCtx, ns, name)
	if err != nil {
		logging.G(ctx).WithError(err).Warn("failed to fetch workflow on early exit")
		return nil
	}
	return wf
}

// abortWorkflow sets the abort annotation on the workflow using a detached context since the
// caller's context may already be cancelled.
func (p *pollingInjector) abortWorkflow(ctx context.Context, ns, name string) {
	abortCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), abortTimeout)
	defer cancel()
	if err := p.chaos.AbortWorkflow(abortCtx, ns, name); err != nil {
		logging.G(ctx).WithError(err).Warn("failed to abort workflow on context cancellation")
	}
}
