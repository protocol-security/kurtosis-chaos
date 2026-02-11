//go:build e2e

package runtime_test

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/protocol-security/kurtosis-chaos/testutil"
	"github.com/protocol-security/kurtosis-chaos/testutil/e2e"
)

func TestRuntimePodOperations_E2E(t *testing.T) {
	ec := e2e.NewE2EContext(t)
	ctx := ec.Ctx()

	enclaveName := "runtime-ops-e2e"
	pkgConfig := testutil.NewPackageConfig(
		testutil.WithServer("server-1"),
		testutil.WithServer("server-2"),
		testutil.WithServer("server-3"),
	)

	_, err := e2e.SetupKurtosisClient(
		t, ec,
		pkgConfig.AsKurtosisConfig(enclaveName),
		e2e.WithStartPackage(),
	)
	require.NoError(t, err)

	rt, _, err := e2e.SetupRuntime(t, enclaveName)
	require.NoError(t, err)

	time.Sleep(5 * time.Second)

	// Collect a pod for subsequent tests
	podList, err := rt.ListPods(ctx, metav1.ListOptions{})
	require.NoError(t, err)
	require.NotEmpty(t, podList.Items)
	testPod := podList.Items[0]

	t.Run("ListPods", func(t *testing.T) {
		list, err := rt.ListPods(ctx, metav1.ListOptions{})
		require.NoError(t, err)
		require.NotEmpty(t, list.Items)
	})

	t.Run("ListPods_WithLabelSelector", func(t *testing.T) {
		list, err := rt.ListPods(ctx, metav1.ListOptions{
			LabelSelector: "kurtosistech.com/enclave-id",
		})
		require.NoError(t, err)
		require.NotEmpty(t, list.Items)
		for _, pod := range list.Items {
			require.Contains(t, pod.Labels, "kurtosistech.com/enclave-id")
		}
	})

	t.Run("GetPod", func(t *testing.T) {
		pod, err := rt.GetPod(ctx, testPod.Name, metav1.GetOptions{})
		require.NoError(t, err)
		require.Equal(t, testPod.Name, pod.Name)
		require.NotEmpty(t, pod.Spec.Containers)
	})

	t.Run("GetPod_NotFound", func(t *testing.T) {
		_, err := rt.GetPod(ctx, "non-existent-pod", metav1.GetOptions{})
		require.Error(t, err)
	})

	t.Run("GetLogs", func(t *testing.T) {
		time.Sleep(3 * time.Second)
		req := rt.GetLogs(testPod.Name, &corev1.PodLogOptions{
			Container: testPod.Spec.Containers[0].Name,
			TailLines: ptr(int64(100)),
		})
		stream, err := req.Stream(ctx)
		if err != nil {
			t.Skipf("logs not available: %v", err)
		}
		defer stream.Close()
		_, err = io.ReadAll(stream)
		require.NoError(t, err)
	})

	t.Run("GetLogs_Previous", func(t *testing.T) {
		req := rt.GetLogs(testPod.Name, &corev1.PodLogOptions{Previous: true})
		require.NotNil(t, req)
		// Streaming previous logs will fail if container hasn't restarted, which is expected
		_, _ = req.Stream(ctx)
	})

	t.Run("ListEvents", func(t *testing.T) {
		list, err := rt.ListEvents(ctx, metav1.ListOptions{})
		require.NoError(t, err)
		require.NotNil(t, list)

		// Verify at least one event relates to our test services
		if len(list.Items) > 0 {
			found := false
			for _, event := range list.Items {
				if strings.Contains(event.InvolvedObject.Name, "server-") {
					found = true
					break
				}
			}
			require.True(t, found, "should have events related to test services")
		}
	})

	t.Run("ListEvents_WithFieldSelector", func(t *testing.T) {
		list, err := rt.ListEvents(ctx, metav1.ListOptions{FieldSelector: "type=Normal"})
		require.NoError(t, err)
		for _, event := range list.Items {
			require.Equal(t, "Normal", event.Type)
		}
	})
}

func ptr[T any](v T) *T { return &v }
