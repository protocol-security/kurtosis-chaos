//go:build e2e

package session

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"

	// initialize registries
	_ "github.com/protocol-security/kurtosis-chaos/artifact/collectors"
	_ "github.com/protocol-security/kurtosis-chaos/chaos/generators"
	_ "github.com/protocol-security/kurtosis-chaos/health/metrics"

	"github.com/protocol-security/kurtosis-chaos/chaos"
	"github.com/protocol-security/kurtosis-chaos/kurtosis"
	"github.com/protocol-security/kurtosis-chaos/logging"
	"github.com/protocol-security/kurtosis-chaos/testutil"
	"github.com/protocol-security/kurtosis-chaos/value"
)

func setupTestContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	t.Cleanup(cancel)
	logger, err := logging.CreateNewLogger(logging.WithLogLevel(logrus.DebugLevel))
	require.NoError(t, err)
	return logging.WithLogger(ctx, logger.WithField("test", t.Name()))
}

// cleanupEnclaves destroys the named enclaves immediately and registers a deferred cleanup.
func cleanupEnclaves(t *testing.T, ctx context.Context, names ...string) {
	t.Helper()
	engine := kurtosis.NewEngine()
	for _, name := range names {
		_ = engine.DestroyEnclave(ctx, name)
	}
	t.Cleanup(func() {
		for _, name := range names {
			_ = engine.DestroyEnclave(ctx, name)
		}
	})
}

func testRootDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join("testdata", "artifacts", t.Name())
	require.NoError(t, os.RemoveAll(dir))
	require.NoError(t, os.MkdirAll(dir, 0o755))
	return dir
}

func newTestConfig(t *testing.T) Config {
	t.Helper()
	pkgConfig := testutil.NewPackageConfig(
		testutil.WithServer("server-1"),
		testutil.WithServer("server-2"),
	)
	return Config{
		KurtosisConfig: kurtosis.Config{
			PackageID:     testutil.GetTestPackageID(),
			PackageConfig: pkgConfig.String(),
		},
	}
}

func newBenignGenerator(t *testing.T, podNames []string) chaos.WorkflowGenerator {
	t.Helper()
	zeroPercent, err := value.NewPercent(0)
	require.NoError(t, err)
	tmpl := chaos.NewTemplateConfig("benign-stress",
		value.NewDuration(5*time.Second),
		chaos.NewStressCPU(
			chaos.SelectorConfig{PodNames: podNames},
			chaos.CPUStress{
				Workers:     value.NewValue[uint](1),
				LoadPercent: zeroPercent,
			},
		),
	)
	builder := chaos.NewWorkflowConfigBuilder().AddTemplate(tmpl)
	require.NoError(t, builder.Err())
	wf, err := builder.Build("benign-stress-workflow", v1alpha1.TypeSerial)
	require.NoError(t, err)
	return wf
}

func newPodKillGenerator(t *testing.T, podNames []string) chaos.WorkflowGenerator {
	t.Helper()
	tmpl := chaos.NewTemplateConfig("pod-kill",
		value.NewDuration(5*time.Second),
		chaos.NewPodKill(chaos.SelectorConfig{PodNames: podNames}, value.NewDuration(0)),
	)
	builder := chaos.NewWorkflowConfigBuilder().AddTemplate(tmpl)
	require.NoError(t, builder.Err())
	wf, err := builder.Build("pod-kill-workflow", v1alpha1.TypeSerial)
	require.NoError(t, err)
	return wf
}

// TestClient_ExperimentDirectoryIsolation_E2E verifies that two experiments write artifacts
// to separate subdirectories under the client's root.
func TestClient_ExperimentDirectoryIsolation_E2E(t *testing.T) {
	ctx := setupTestContext(t)
	rootDir := testRootDir(t)
	cfg := newTestConfig(t)
	gen := newBenignGenerator(t, []string{"server-1", "server-2"})
	gen2 := newPodKillGenerator(t, []string{"server-2"})

	cleanupEnclaves(t, ctx, "enclave-a", "enclave-b")

	sc, err := NewClient(rootDir, WithSkipVersionValidation(true))
	require.NoError(t, err)

	expA, err := sc.NewExperiment("session-a", "enclave-a", cfg)
	require.NoError(t, err)
	expB, err := sc.NewExperiment("session-b", "enclave-b", cfg)
	require.NoError(t, err)

	_, err = expA.Run(ctx, gen)
	require.NoError(t, err)

	_, err = expB.Run(ctx, gen2)
	require.NoError(t, err)

	dirA := filepath.Join(rootDir, "session-a", "enclave-a")
	dirB := filepath.Join(rootDir, "session-b", "enclave-b")

	entriesA, err := os.ReadDir(dirA)
	require.NoError(t, err, "session-a artifact directory should exist")
	require.NotEmpty(t, entriesA, "session-a artifact directory should contain files")

	entriesB, err := os.ReadDir(dirB)
	require.NoError(t, err, "session-b artifact directory should exist")
	require.NotEmpty(t, entriesB, "session-b artifact directory should contain files")
}

// TestClient_MultipleExperiments_E2E verifies that a single client can run multiple experiments
// with different enclave names, each producing its own artifact subdirectory.
func TestClient_MultipleExperiments_E2E(t *testing.T) {
	ctx := setupTestContext(t)
	rootDir := testRootDir(t)
	cfg := newTestConfig(t)
	gen := newBenignGenerator(t, []string{"server-1", "server-2"})

	cleanupEnclaves(t, ctx, "run-1", "run-2")

	sc, err := NewClient(rootDir, WithSkipVersionValidation(true))
	require.NoError(t, err)

	exp1, err := sc.NewExperiment("multi-run", "run-1", cfg)
	require.NoError(t, err)
	_, err = exp1.Run(ctx, gen)
	require.NoError(t, err)

	exp2, err := sc.NewExperiment("multi-run", "run-2", cfg)
	require.NoError(t, err)
	_, err = exp2.Run(ctx, gen)
	require.NoError(t, err)

	dir1 := filepath.Join(rootDir, "multi-run", "run-1")
	dir2 := filepath.Join(rootDir, "multi-run", "run-2")

	entries1, err := os.ReadDir(dir1)
	require.NoError(t, err, "run-1 artifact directory should exist")
	require.NotEmpty(t, entries1, "run-1 artifact directory should contain files")

	entries2, err := os.ReadDir(dir2)
	require.NoError(t, err, "run-2 artifact directory should exist")
	require.NotEmpty(t, entries2, "run-2 artifact directory should contain files")
}

// TestClient_EnclaveNameOverlap_E2E verifies that creating an experiment with an enclave
// name that already exists returns an error from the kurtosis client.
func TestClient_EnclaveNameOverlap_E2E(t *testing.T) {
	ctx := setupTestContext(t)
	cfg := newTestConfig(t)

	cleanupEnclaves(t, ctx, "overlap-test")

	sc, err := NewClient(t.TempDir(), WithSkipVersionValidation(true))
	require.NoError(t, err)

	// Create an enclave externally so the name is already taken.
	extClient, err := kurtosis.NewClient(ctx,
		"overlap-test",
		kurtosis.WithPackageID(testutil.GetTestPackageID()),
		kurtosis.WithPackageConfig(testutil.NewPackageConfig().String()),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = extClient.DestroyEnclave(ctx) })

	// NewExperiment eagerly creates the enclave, so the conflict is detected here.
	_, err = sc.NewExperiment("overlap", "overlap-test", cfg)
	require.Error(t, err, "should fail when enclave name already exists")
}

// TestClient_ParallelExperiments_E2E runs experiments concurrently to verify that the K8s
// client, enclave lifecycle, and artifact writes don't interfere.
func TestClient_ParallelExperiments_E2E(t *testing.T) {
	ctx := setupTestContext(t)
	rootDir := testRootDir(t)
	cfg := newTestConfig(t)

	cleanupEnclaves(t, ctx, "enclave-0", "enclave-1", "enclave-2")

	sc, err := NewClient(rootDir, WithSkipVersionValidation(true))
	require.NoError(t, err)

	const numExperiments = 3
	experiments := make([]*Experiment, numExperiments)
	enclaveNames := make([]string, numExperiments)
	for i := range numExperiments {
		name := fmt.Sprintf("parallel-%d", i)
		enclaveNames[i] = fmt.Sprintf("enclave-%d", i)
		experiments[i], err = sc.NewExperiment(name, enclaveNames[i], cfg)
		require.NoError(t, err)
	}

	var wg sync.WaitGroup
	errs := make([]error, numExperiments)
	for i := range numExperiments {
		wg.Add(1)
		go func() {
			defer wg.Done()
			gen := newBenignGenerator(t, []string{"server-1", "server-2"})
			_, errs[i] = experiments[i].Run(ctx, gen)
		}()
	}
	wg.Wait()

	for i := range numExperiments {
		require.NoError(t, errs[i], "experiment parallel-%d should succeed", i)

		dir := filepath.Join(rootDir, fmt.Sprintf("parallel-%d", i), enclaveNames[i])
		entries, err := os.ReadDir(dir)
		require.NoError(t, err, "parallel-%d artifact directory should exist", i)
		require.NotEmpty(t, entries, "parallel-%d artifact directory should contain files", i)
	}
}
