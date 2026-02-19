//go:build e2e

package artifact_test

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/yaml"

	"github.com/protocol-security/kurtosis-chaos/artifact"
	_ "github.com/protocol-security/kurtosis-chaos/artifact/collectors"
	"github.com/protocol-security/kurtosis-chaos/artifact/collectors/podinfo"
	"github.com/protocol-security/kurtosis-chaos/internal/store"
	"github.com/protocol-security/kurtosis-chaos/testutil"
	"github.com/protocol-security/kurtosis-chaos/testutil/e2e"
)

func TestArtifactCollection_E2E(t *testing.T) {
	enclaveName := "artifact-e2e"
	pkgConfig := testutil.NewPackageConfig(
		testutil.WithServer("server-1"),
		testutil.WithServer("server-2"),
		testutil.WithServer("server-3"),
	)

	env := e2e.NewTestEnvironment(t, pkgConfig.AsKurtosisConfig(enclaveName),
		e2e.WithStartPackage(),
		e2e.WithTimeout(5*time.Minute),
	)

	ctx := env.Ctx()
	rt := env.Reader()

	time.Sleep(10 * time.Second)

	reg := artifact.GetRegistry()
	elems := reg.List(artifact.DefaultCollectorTag)
	require.NotEmpty(t, elems, "expected at least one default collector")

	collectors := make(map[string]artifact.Collector, len(elems))
	for _, elem := range elems {
		c, buildErr := elem.Build(nil)
		require.NoError(t, buildErr)
		collectors[elem.Info.Name] = c
	}

	s, err := store.NewDiskStore(filepath.Join(t.TempDir(), "store"))
	require.NoError(t, err)
	defer s.Close()

	mgr := artifact.NewManager(s, collectors)
	require.NoError(t, mgr.StartCollectors(ctx, rt))

	stopCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	require.NoError(t, mgr.StopCollectors(stopCtx))

	verifyPodSummary(t, s, "server-1", "server-2", "server-3")
}

func TestArtifactRecording_E2E(t *testing.T) {
	enclaveName := "artifact-rec-e2e"
	pkgConfig := testutil.NewPackageConfig(
		testutil.WithServer("server-1"),
		testutil.WithServer("server-2"),
	)

	env := e2e.NewTestEnvironment(t, pkgConfig.AsKurtosisConfig(enclaveName),
		e2e.WithStartPackage(), e2e.WithTimeout(5*time.Minute))
	ctx := env.Ctx()
	rt := env.Reader()

	time.Sleep(10 * time.Second)

	reg := artifact.GetRegistry()
	elems := reg.List(artifact.DefaultCollectorTag)
	require.NotEmpty(t, elems, "expected at least one default collector")

	collectors := make(map[string]artifact.Collector, len(elems))
	for _, elem := range elems {
		c, buildErr := elem.Build(nil)
		require.NoError(t, buildErr)
		collectors[elem.Info.Name] = c
	}

	s, err := store.NewDiskStore(filepath.Join(t.TempDir(), "store"))
	require.NoError(t, err)
	defer s.Close()

	mgr := artifact.NewManager(s, collectors)
	require.NoError(t, mgr.StartCollectors(ctx, rt))

	time.Sleep(15 * time.Second)

	stopCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	require.NoError(t, mgr.StopCollectors(stopCtx))
}

func verifyPodSummary(t *testing.T, s store.Store, expectedPods ...string) {
	t.Helper()

	sub, err := s.Store(podinfo.CollectorName)
	require.NoError(t, err)

	rc, err := sub.Open(podinfo.SummaryFilename)
	require.NoError(t, err)
	defer rc.Close()

	data, err := io.ReadAll(rc)
	require.NoError(t, err)
	require.NotEmpty(t, data)

	var report struct {
		Pods map[string]any `json:"pods"`
	}
	require.NoError(t, yaml.Unmarshal(data, &report))
	require.NotEmpty(t, report.Pods, "pod summary should contain at least one pod")

	content := string(data)
	for _, pod := range expectedPods {
		assert.True(t, strings.Contains(content, pod), "pod summary should contain %s", pod)
	}
}
