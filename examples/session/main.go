// Package main demonstrates running chaos experiments against a shared Kurtosis enclave.
//
// Two workflow YAML files are loaded and run sequentially against the same enclave:
// a light CPU stress (expected to pass) and a generated pod-kill (expected to fail).
// Each iteration creates a fresh experiment from the same session.Client and enclave
// configuration.
//
// The session config and workflows are loaded from disk — the same files can be passed
// to the CLI via:
//
//	kurtosis-chaos session run \
//	  -c examples/session/config.yaml \
//	  -w examples/session/stress-workflow.yaml \
//	  -e example-enclave
//
// Prerequisites: a running K8s cluster with Chaos Mesh and Kurtosis installed.
package main

import (
	"context"
	"fmt"
	"os"

	"sigs.k8s.io/yaml"

	// Blank imports register default health metrics, artifact collectors, and chaos generators
	// with the global registries. Without these, the session runs with empty registries —
	// no health checks, no artifact collection, and no built-in generators.
	_ "github.com/protocol-security/kurtosis-chaos/artifact/collectors"
	_ "github.com/protocol-security/kurtosis-chaos/chaos/generators"
	_ "github.com/protocol-security/kurtosis-chaos/health/metrics"

	// The pod-kill workflow references the service-pod-kill generator from this example package.
	_ "github.com/protocol-security/kurtosis-chaos/examples/workflow-generator"

	"github.com/protocol-security/kurtosis-chaos/chaos"
	"github.com/protocol-security/kurtosis-chaos/session"
)

const (
	rootDir     = "./experiment-output"
	configPath  = "examples/session/config.yaml"
	enclaveName = "example-enclave"
)

// workflows lists the workflow YAML files to run in order.
var workflows = []string{
	"examples/session/stress-workflow.yaml",
	"examples/session/pod-kill-workflow.yaml",
}

func main() {
	ctx := context.Background()

	sessionCfg, err := loadConfig(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}

	// A single client handles K8s authentication and Chaos Mesh validation once.
	// All experiments created from this client share the same cluster connection.
	client, err := session.NewClient(rootDir, session.WithSkipVersionValidation(true))
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to create client: %v\n", err)
		os.Exit(1)
	}

	for _, path := range workflows {
		wf, err := loadWorkflow(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", path, err)
			continue
		}

		exp, err := client.NewExperiment(wf.Name, enclaveName, sessionCfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: creating experiment: %v\n", wf.Name, err)
			continue
		}

		report, err := exp.Run(ctx, wf)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", wf.Name, err)
			continue
		}

		fmt.Printf("%s: passed=%v\n", wf.Name, report.Passed)
	}
}

func loadConfig(path string) (session.Config, error) {
	data, err := os.ReadFile(path) //nolint:gosec // trusted path from package-level const
	if err != nil {
		return session.Config{}, fmt.Errorf("reading %s: %w", path, err)
	}
	var cfg session.Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return session.Config{}, fmt.Errorf("parsing %s: %w", path, err)
	}
	return cfg, nil
}

// loadWorkflow reads a YAML file and unmarshals it into a WorkflowConfig.
func loadWorkflow(path string) (chaos.WorkflowConfig, error) {
	data, err := os.ReadFile(path) //nolint:gosec // trusted paths from package-level var
	if err != nil {
		return chaos.WorkflowConfig{}, fmt.Errorf("reading %s: %w", path, err)
	}

	var wf chaos.WorkflowConfig
	if err := yaml.Unmarshal(data, &wf); err != nil {
		return chaos.WorkflowConfig{}, fmt.Errorf("parsing %s: %w", path, err)
	}
	return wf, nil
}
