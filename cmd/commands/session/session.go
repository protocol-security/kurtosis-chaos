package session

import (
	"fmt"
	"io"
	"os"

	"github.com/urfave/cli/v2"
	"sigs.k8s.io/yaml"

	"github.com/protocol-security/kurtosis-chaos/chaos"
	"github.com/protocol-security/kurtosis-chaos/logging"
	sessionlib "github.com/protocol-security/kurtosis-chaos/session"

	_ "github.com/protocol-security/kurtosis-chaos/artifact/collectors"
	_ "github.com/protocol-security/kurtosis-chaos/chaos/generators"
	_ "github.com/protocol-security/kurtosis-chaos/health/metrics"
)

// NewCommand returns the session CLI command.
func NewCommand() *cli.Command {
	return &cli.Command{
		Name:  "session",
		Usage: "manage experiment sessions",
		Subcommands: []*cli.Command{
			newRunCommand(),
		},
	}
}

func newRunCommand() *cli.Command {
	return &cli.Command{
		Name:  "run",
		Usage: "run a chaos experiment session",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "config",
				Aliases: []string{"c"},
				Usage:   "path to session config YAML (required unless --attach)",
			},
			&cli.StringFlag{
				Name:     "workflow",
				Aliases:  []string{"w"},
				Usage:    "path to chaos workflow YAML",
				Required: true,
			},
			&cli.StringFlag{
				Name:     "enclave",
				Aliases:  []string{"e"},
				Usage:    "enclave name for the experiment",
				Required: true,
			},
			&cli.StringFlag{
				Name:    "output",
				Aliases: []string{"o"},
				Usage:   "directory to write artifacts and logs",
			},
			&cli.StringFlag{
				Name:    "kubeconfig",
				Aliases: []string{"k"},
				Usage:   "path to kubeconfig file",
				EnvVars: []string{"KUBECONFIG"},
			},
			&cli.StringFlag{
				Name:  "namespace",
				Usage: "chaos-mesh namespace",
			},
			&cli.BoolFlag{
				Name:  "skip-version-check",
				Usage: "skip K8s and Chaos Mesh version validation",
			},
			&cli.BoolFlag{
				Name:  "attach",
				Usage: "attach to an existing enclave instead of creating one",
			},
		},
		Action: runSession,
	}
}

func runSession(c *cli.Context) error {
	ctx := c.Context
	log := logging.G(ctx).WithField(logging.ComponentKey, "session")

	var cfg sessionlib.Config
	if cp := c.String("config"); cp != "" {
		var err error
		cfg, err = loadConfig(cp)
		if err != nil {
			return err
		}
	} else if !c.Bool("attach") {
		return fmt.Errorf("--config is required unless --attach is set")
	}

	wf, err := loadWorkflowConfig(c.String("workflow"))
	if err != nil {
		return err
	}

	enclaveName := c.String("enclave")

	opts := []sessionlib.Option{}
	if kp := c.String("kubeconfig"); kp != "" {
		opts = append(opts, sessionlib.WithKubeConfigPath(kp))
	}
	if ns := c.String("namespace"); ns != "" {
		opts = append(opts, sessionlib.WithChaosMeshNamespace(ns))
	}
	if c.Bool("skip-version-check") {
		opts = append(opts, sessionlib.WithSkipVersionValidation(true))
	}

	sc, err := sessionlib.NewClient(c.String("output"), opts...)
	if err != nil {
		return fmt.Errorf("creating session client: %w", err)
	}

	var exp *sessionlib.Experiment
	if c.Bool("attach") {
		exp, err = sc.AttachExperiment(wf.Name, enclaveName, cfg)
	} else {
		exp, err = sc.NewExperiment(wf.Name, enclaveName, cfg)
	}
	if err != nil {
		return fmt.Errorf("creating experiment: %w", err)
	}

	if err := wf.Validate(); err != nil {
		return fmt.Errorf("invalid workflow config: %w", err)
	}

	log.WithField(logging.WorkflowKey, wf.Name).Info("starting experiment")
	fmt.Fprintf(c.App.Writer, "Running workflow %q against enclave %q\n", wf.Name, enclaveName)

	report, err := exp.Run(ctx, wf)
	if err != nil {
		return fmt.Errorf("executing experiment: %w", err)
	}

	printReport(c.App.Writer, report)

	if !report.Passed {
		return fmt.Errorf("experiment failed")
	}
	return nil
}

func loadConfig(path string) (sessionlib.Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return sessionlib.Config{}, fmt.Errorf("reading config: %w", err)
	}
	var cfg sessionlib.Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return sessionlib.Config{}, fmt.Errorf("parsing config: %w", err)
	}
	return cfg, nil
}

func loadWorkflowConfig(path string) (chaos.WorkflowConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return chaos.WorkflowConfig{}, fmt.Errorf("reading workflow config: %w", err)
	}
	var wf chaos.WorkflowConfig
	if err := yaml.Unmarshal(data, &wf); err != nil {
		return chaos.WorkflowConfig{}, fmt.Errorf("parsing workflow config: %w", err)
	}
	return wf, nil
}

const (
	statusPassed = "PASSED"
	statusFailed = "FAILED"
)

//nolint:errcheck // CLI output
func printReport(w io.Writer, report sessionlib.Report) {
	fmt.Fprintln(w)
	fmt.Fprintln(w, "--- Experiment Report ---")
	fmt.Fprintf(w, "Duration: %s\n", report.Duration.Sample())

	if report.PreInjectionReport != nil {
		st := statusPassed
		if !report.PreInjectionReport.Passed {
			st = statusFailed
		}
		fmt.Fprintf(w, "Pre-injection:  %s (%d metrics)\n",
			st, len(report.PreInjectionReport.MetricResults),
		)
	}

	if report.PostInjectionReport != nil {
		st := statusPassed
		if !report.PostInjectionReport.Passed {
			st = statusFailed
		}
		fmt.Fprintf(w, "Post-injection: %s (%d metrics)\n",
			st, len(report.PostInjectionReport.MetricResults),
		)
	}

	result := statusPassed
	if !report.Passed {
		result = statusFailed
	}
	fmt.Fprintf(w, "Result: %s\n", result)
}
