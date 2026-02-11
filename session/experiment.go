package session

import (
	"context"
	"fmt"
	"time"

	"github.com/protocol-security/kurtosis-chaos/artifact"
	"github.com/protocol-security/kurtosis-chaos/chaos"
	"github.com/protocol-security/kurtosis-chaos/health"
	"github.com/protocol-security/kurtosis-chaos/internal/injector"
	"github.com/protocol-security/kurtosis-chaos/kurtosis"
	"github.com/protocol-security/kurtosis-chaos/logging"
	"github.com/protocol-security/kurtosis-chaos/runtime"
	"github.com/sirupsen/logrus"
	"sigs.k8s.io/yaml"
)

// Experiment orchestrates a single chaos experiment lifecycle: setup, execution, and teardown.
type Experiment struct {
	runtimeReader    runtime.Reader
	workflowInjector injector.Injector
	kurtosisClient   kurtosis.Client
	preMonitor       health.Monitor
	postMonitor      health.Monitor
	artifactsManager *artifact.Manager
}

const (
	experimentReportPath   = "experiment-report.yaml"
	collectorDrainDeadline = 2 * time.Minute
)

// Run executes the full experiment lifecycle: setup, pre-injection checks, workflow injection,
// post-injection checks, and teardown.
func (e *Experiment) Run(ctx context.Context, gen chaos.WorkflowGenerator) (Report, error) {
	if err := e.setup(ctx); err != nil {
		return Report{}, fmt.Errorf("failed to setup: %w", err)
	}

	report, runErr := e.execute(ctx, gen)

	if err := e.writeReport(ctx, report); err != nil {
		logging.G(ctx).WithError(err).Warn("failed to write experiment report")
	}
	if err := e.teardown(ctx); err != nil {
		logging.G(ctx).WithError(err).Warn("teardown failed")
	}

	if runErr != nil {
		return report, fmt.Errorf("experiment failed: %w", runErr)
	}
	return report, nil
}

func (e *Experiment) setup(ctx context.Context) error {
	exists, err := e.runtimeReader.EnclaveExists(ctx)
	if err != nil {
		return fmt.Errorf("failed to check enclave: %w", err)
	}
	if !exists {
		return fmt.Errorf("enclave %s does not exist", e.runtimeReader.EnclaveName())
	}

	isRunning, err := e.runtimeReader.IsPackageRunning(ctx)
	if err != nil {
		return fmt.Errorf("failed to check if package is running: %w", err)
	}
	if !isRunning {
		if e.kurtosisClient == nil {
			return fmt.Errorf("package is not running in enclave %s", e.runtimeReader.EnclaveName())
		}
		if err := e.kurtosisClient.StartPackage(ctx); err != nil {
			return fmt.Errorf("failed to start package: %w", err)
		}
	}

	if err := e.artifactsManager.StartCollectors(ctx, e.runtimeReader); err != nil {
		return fmt.Errorf("failed to start artifact collectors: %w", err)
	}

	return nil
}

func (e *Experiment) execute(ctx context.Context, gen chaos.WorkflowGenerator) (Report, error) {
	log := logging.G(ctx).WithField(logging.ModuleKey, "experiment")
	log.Debug("starting experiment")
	report := Report{StartTime: time.Now()}

	isRunning, err := e.runtimeReader.IsPackageRunning(ctx)
	if err != nil {
		report.end()
		return report, fmt.Errorf("failed to check package status: %w", err)
	}
	if !isRunning {
		report.end()
		return report, fmt.Errorf("package is not running")
	}
	log.Trace("package running")

	log.Debug("running pre-injection monitor")
	pimr := e.preMonitor.Run(ctx, e.runtimeReader)
	report.PreInjectionReport = &pimr
	if !pimr.Passed {
		passed, failed, errored := getPassFailErrLogFields(pimr)
		log.WithFields(logrus.Fields{
			"passed":  passed,
			"failed":  failed,
			"errored": errored,
		}).Warn("pre-injection checks failed")
		report.end()
		return report, fmt.Errorf("pre-injection monitor failed")
	}
	passed, _, _ := getPassFailErrLogFields(pimr)
	log.WithField("passed", passed).Debug("pre-injection checks passed")

	log.Debug("generating chaos workflow")
	wf, err := gen.Generate(ctx, e.runtimeReader)
	if err != nil {
		report.end()
		return report, fmt.Errorf("failed to generate workflow: %w", err)
	}
	report.Workflow = wf
	log.WithField(logging.WorkflowKey, wf.Name).Debug("workflow generated")

	log.WithField(logging.WorkflowKey, wf.Name).Debug("injecting workflow")
	wf, err = e.workflowInjector.Inject(ctx, wf)
	if err != nil {
		report.end()
		return report, fmt.Errorf("failed to inject workflow: %w", err)
	}
	report.Workflow = wf
	log.WithField(logging.WorkflowKey, wf.Name).Info("workflow injected")

	log.Debug("running post-injection monitor")
	pomr := e.postMonitor.Run(ctx, e.runtimeReader)
	report.PostInjectionReport = &pomr
	if !pomr.Passed {
		passed, failed, errored := getPassFailErrLogFields(pomr)
		log.WithFields(logrus.Fields{
			"passed":  passed,
			"failed":  failed,
			"errored": errored,
		}).Warn("post-injection monitor failed")
	} else {
		passed, _, _ := getPassFailErrLogFields(pomr)
		log.WithField("passed", passed).Debug("post-injection checks passed")
	}
	report.end()
	log.WithField(logging.DurationKey, report.Duration).WithField("passed", report.Passed).
		Info("experiment completed")
	return report, nil
}

func (e *Experiment) teardown(ctx context.Context) error {
	drainCtx, drainCancel := context.WithTimeout(ctx, collectorDrainDeadline)
	if err := e.artifactsManager.StopCollectors(drainCtx); err != nil {
		logging.G(ctx).WithError(err).Warn("collector shutdown completed with errors")
	}
	drainCancel()

	if e.kurtosisClient != nil {
		if err := e.kurtosisClient.DestroyEnclave(ctx); err != nil {
			return fmt.Errorf("failed to destroy enclave: %w", err)
		}
	}

	if err := e.artifactsManager.Close(); err != nil {
		logging.G(ctx).WithError(err).Warn("failed to close artifact store")
	}
	return nil
}

func (e *Experiment) writeReport(ctx context.Context, report Report) error {
	w, err := e.artifactsManager.Store().Writer(experimentReportPath)
	if err != nil {
		return fmt.Errorf("failed to create report writer: %w", err)
	}
	defer w.Close()

	data, err := yaml.Marshal(report)
	if err != nil {
		return fmt.Errorf("failed to marshal report: %w", err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("failed to write report: %w", err)
	}

	return nil
}

func getPassFailErrLogFields(r health.MonitorReport) ([]string, []string, []string) {
	passed := []string{}
	failed := []string{}
	errored := []string{}
	for i := range r.MetricResults {
		if r.MetricResults[i].Passed {
			passed = append(passed, r.MetricResults[i].Name)
			continue
		}
		if len(r.MetricResults[i].Errors) > 0 {
			errored = append(errored, r.MetricResults[i].Name)
			continue
		}
		failed = append(failed, r.MetricResults[i].Name)
	}
	return passed, failed, errored
}
