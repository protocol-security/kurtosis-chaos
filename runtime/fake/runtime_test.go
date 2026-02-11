//nolint:errcheck,gosec // test file for fake implementation
package fake_test

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/protocol-security/kurtosis-chaos/logging"
	"github.com/protocol-security/kurtosis-chaos/runtime/fake"
)

func testContext(t *testing.T) context.Context {
	t.Helper()
	testLogger, err := logging.CreateNewLogger(logging.WithLogLevel(logrus.ErrorLevel))
	require.NoError(t, err)
	return logging.WithLogger(context.Background(), testLogger.WithFields(logrus.Fields{}))
}

func TestNewRuntime_DefaultState(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	rt := fake.NewRuntime("test-enclave")

	require.NotNil(t, rt)
	require.Equal(t, "test-enclave", rt.Namespace())

	exists, err := rt.EnclaveExists(ctx)
	require.NoError(t, err)
	require.True(t, exists)
}

func TestRuntime_GetPod_Success(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-pod",
			Namespace: "test-enclave",
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: "test"}},
		},
	}

	rt := fake.NewRuntime("test-enclave", fake.WithPods(pod))

	result, err := rt.GetPod(ctx, "test-pod", metav1.GetOptions{})

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, "test-pod", result.Name)
	require.Equal(t, "test-enclave", result.Namespace)
}

func TestRuntime_GetPod_NotFound(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	rt := fake.NewRuntime("test-enclave")

	result, err := rt.GetPod(ctx, "nonexistent", metav1.GetOptions{})

	require.Error(t, err)
	require.Nil(t, result)
}

func TestRuntime_GetPod_WithError(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	testErr := errors.New("k8s api error")
	rt := fake.NewRuntime("test-enclave", fake.WithGetPodError(testErr))

	result, err := rt.GetPod(ctx, "test-pod", metav1.GetOptions{})

	require.ErrorIs(t, err, testErr)
	require.Nil(t, result)
}

func TestRuntime_ListPods_Success(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	pod1 := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "pod-1",
			Namespace: "test-enclave",
		},
	}
	pod2 := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "pod-2",
			Namespace: "test-enclave",
		},
	}

	rt := fake.NewRuntime("test-enclave", fake.WithPods(pod1, pod2))

	result, err := rt.ListPods(ctx, metav1.ListOptions{})

	require.NoError(t, err)
	require.Len(t, result.Items, 2)
}

func TestRuntime_ListPods_Empty(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	rt := fake.NewRuntime("test-enclave")

	result, err := rt.ListPods(ctx, metav1.ListOptions{})

	require.NoError(t, err)
	require.Empty(t, result.Items)
}

func TestRuntime_ListPods_WithError(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	testErr := errors.New("list pods error")
	rt := fake.NewRuntime("test-enclave", fake.WithListPodsError(testErr))

	result, err := rt.ListPods(ctx, metav1.ListOptions{})

	require.ErrorIs(t, err, testErr)
	require.Nil(t, result)
}

func TestRuntime_GetLogs_Success(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	logContent := "log line 1\nlog line 2\nlog line 3\n"
	rt := fake.NewRuntime("test-enclave", fake.WithPodLogs(map[string]string{
		"test-pod": logContent,
	}))

	req := rt.GetLogs("test-pod", &corev1.PodLogOptions{})

	require.NotNil(t, req)

	stream, err := req.Stream(ctx)
	require.NoError(t, err)
	require.NotNil(t, stream)

	defer stream.Close()

	data, err := io.ReadAll(stream)
	require.NoError(t, err)
	require.Equal(t, logContent, string(data))
}

func TestRuntime_GetLogs_EmptyWhenPodNotConfigured(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	rt := fake.NewRuntime("test-enclave")

	req := rt.GetLogs("nonexistent-pod", &corev1.PodLogOptions{})

	stream, err := req.Stream(ctx)
	require.NoError(t, err)

	data, err := io.ReadAll(stream)
	require.NoError(t, err)
	require.Empty(t, string(data))

	stream.Close()
}

func TestRuntime_GetLogs_WithError(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	testErr := errors.New("log stream error")
	rt := fake.NewRuntime("test-enclave", fake.WithGetLogsError(testErr))

	req := rt.GetLogs("test-pod", &corev1.PodLogOptions{})

	stream, err := req.Stream(ctx)
	require.ErrorIs(t, err, testErr)
	require.Nil(t, stream)
}

func TestRuntime_ListEvents_Success(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	event1 := &corev1.Event{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "event-1",
			Namespace: "test-enclave",
		},
		Message: "Pod started",
	}
	event2 := &corev1.Event{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "event-2",
			Namespace: "test-enclave",
		},
		Message: "Pod completed",
	}

	rt := fake.NewRuntime("test-enclave", fake.WithEvents(event1, event2))

	result, err := rt.ListEvents(ctx, metav1.ListOptions{})

	require.NoError(t, err)
	require.Len(t, result.Items, 2)
}

func TestRuntime_ListEvents_WithError(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	testErr := errors.New("list events error")
	rt := fake.NewRuntime("test-enclave", fake.WithListEventsError(testErr))

	result, err := rt.ListEvents(ctx, metav1.ListOptions{})

	require.ErrorIs(t, err, testErr)
	require.Nil(t, result)
}
