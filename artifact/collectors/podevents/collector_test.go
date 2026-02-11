package podevents_test

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/watch"
	"sigs.k8s.io/yaml"

	"github.com/protocol-security/kurtosis-chaos/artifact/collectors/podevents"
	"github.com/protocol-security/kurtosis-chaos/internal/store"
	"github.com/protocol-security/kurtosis-chaos/logging"
	runtimefake "github.com/protocol-security/kurtosis-chaos/runtime/fake"
)

func testContext(t *testing.T) context.Context {
	t.Helper()
	logger, err := logging.CreateNewLogger(logging.WithLogLevel(logrus.ErrorLevel))
	require.NoError(t, err)
	return logging.WithLogger(
		context.Background(), logger.WithField("test", t.Name()),
	)
}

func stopTimeout(t *testing.T) (context.Context, context.CancelFunc) {
	t.Helper()
	return context.WithTimeout(context.Background(), 5*time.Second)
}

func TestNewPodEventsRecorder(t *testing.T) {
	t.Parallel()
	rec, err := podevents.NewRecorder(podevents.DefaultConfig())
	require.NoError(t, err)
	require.NotNil(t, rec)
}

func TestRecorder_SinglePodEvents(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	baseTime := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)

	w := watch.NewFakeWithChanSize(100, false)
	w.Add(runtimefake.CreateTestEvent(
		"e1", "test-ns", "pod-1", "Normal", "Started", "Container started", baseTime,
	))
	w.Add(runtimefake.CreateTestEvent(
		"e2", "test-ns", "pod-1", "Normal", "Pulled", "Image pulled",
		baseTime.Add(1*time.Second),
	))
	w.Stop()

	rt := runtimefake.NewRuntime("test-ns", runtimefake.WithEventWatcher(w))
	s, err := store.NewDiskStore(t.TempDir(), store.AllowExistingRoot())
	require.NoError(t, err)

	rec, err := podevents.NewRecorder(podevents.DefaultConfig())
	require.NoError(t, err)

	require.NoError(t, rec.Start(ctx, rt, s.Writer))
	time.Sleep(200 * time.Millisecond)

	stopCtx, cancel := stopTimeout(t)
	defer cancel()
	require.NoError(t, rec.Stop(stopCtx))

	records := readRecords(t, s, "pod-1-events.yaml")
	require.Len(t, records, 2)
	assert.Equal(t, "Started", records[0].Reason)
	assert.Equal(t, "Pulled", records[1].Reason)
}

func TestRecorder_MultiplePods(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	baseTime := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)

	w := watch.NewFakeWithChanSize(100, false)
	w.Add(runtimefake.CreateTestEvent(
		"e1", "test-ns", "pod-1", "Normal", "Started", "Started", baseTime,
	))
	w.Add(runtimefake.CreateTestEvent(
		"e2", "test-ns", "pod-2", "Normal", "Pulled", "Pulled", baseTime,
	))
	w.Add(runtimefake.CreateTestEvent(
		"e3", "test-ns", "pod-1", "Warning", "Failed", "Failed",
		baseTime.Add(1*time.Second),
	))
	w.Stop()

	rt := runtimefake.NewRuntime("test-ns", runtimefake.WithEventWatcher(w))
	s, err := store.NewDiskStore(t.TempDir(), store.AllowExistingRoot())
	require.NoError(t, err)

	rec, err := podevents.NewRecorder(podevents.DefaultConfig())
	require.NoError(t, err)

	require.NoError(t, rec.Start(ctx, rt, s.Writer))
	time.Sleep(200 * time.Millisecond)

	stopCtx, cancel := stopTimeout(t)
	defer cancel()
	require.NoError(t, rec.Stop(stopCtx))

	pod1 := readRecords(t, s, "pod-1-events.yaml")
	require.Len(t, pod1, 2)
	assert.Equal(t, "Started", pod1[0].Reason)
	assert.Equal(t, "Failed", pod1[1].Reason)

	pod2 := readRecords(t, s, "pod-2-events.yaml")
	require.Len(t, pod2, 1)
	assert.Equal(t, "Pulled", pod2[0].Reason)
}

func TestRecorder_EventFieldsPreserved(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)
	baseTime := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)

	w := watch.NewFakeWithChanSize(100, false)
	w.Add(runtimefake.CreateTestEventWithComponent(
		"e1", "test-ns", "pod-1",
		"Warning", "FailedScheduling", "0/1 nodes available",
		"default-scheduler", "control-plane",
		baseTime, 3,
	))
	w.Stop()

	rt := runtimefake.NewRuntime("test-ns", runtimefake.WithEventWatcher(w))
	s, err := store.NewDiskStore(t.TempDir(), store.AllowExistingRoot())
	require.NoError(t, err)

	rec, err := podevents.NewRecorder(podevents.DefaultConfig())
	require.NoError(t, err)

	require.NoError(t, rec.Start(ctx, rt, s.Writer))
	time.Sleep(200 * time.Millisecond)

	stopCtx, cancel := stopTimeout(t)
	defer cancel()
	require.NoError(t, rec.Stop(stopCtx))

	records := readRecords(t, s, "pod-1-events.yaml")
	require.Len(t, records, 1)
	e := records[0]
	assert.Equal(t, "Warning", e.Type)
	assert.Equal(t, "FailedScheduling", e.Reason)
	assert.Equal(t, "0/1 nodes available", e.Message)
	assert.Equal(t, "default-scheduler", e.Source.Component)
	assert.Equal(t, "control-plane", e.Source.Host)
	assert.Equal(t, int32(3), e.Count)
	assert.Equal(t, "Pod", e.InvolvedObject.Kind)
	assert.Equal(t, "pod-1", e.InvolvedObject.Name)
}

func TestRecorder_WatchError(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)

	watchErr := errors.New("watch failed")
	rt := runtimefake.NewRuntime("test-ns", runtimefake.WithWatchEventsError(watchErr))
	s, err := store.NewDiskStore(t.TempDir(), store.AllowExistingRoot())
	require.NoError(t, err)

	rec, err := podevents.NewRecorder(podevents.DefaultConfig())
	require.NoError(t, err)

	require.NoError(t, rec.Start(ctx, rt, s.Writer))

	// Let the goroutine hit WatchEvents and fail before Stop cancels the context.
	time.Sleep(100 * time.Millisecond)

	stopCtx, cancel := stopTimeout(t)
	defer cancel()
	err = rec.Stop(stopCtx)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "watch failed")
}

func TestRecorder_NoEvents(t *testing.T) {
	t.Parallel()
	ctx := testContext(t)

	w := watch.NewFakeWithChanSize(100, false)
	w.Stop()

	rt := runtimefake.NewRuntime("test-ns", runtimefake.WithEventWatcher(w))
	s, err := store.NewDiskStore(t.TempDir(), store.AllowExistingRoot())
	require.NoError(t, err)

	rec, err := podevents.NewRecorder(podevents.DefaultConfig())
	require.NoError(t, err)

	require.NoError(t, rec.Start(ctx, rt, s.Writer))
	time.Sleep(200 * time.Millisecond)

	stopCtx, cancel := stopTimeout(t)
	defer cancel()
	require.NoError(t, rec.Stop(stopCtx))
}

func TestRecorder_ContextCancellation(t *testing.T) {
	t.Parallel()
	ctx, ctxCancel := context.WithCancel(testContext(t))

	rt := runtimefake.NewRuntime("test-ns")
	s, err := store.NewDiskStore(t.TempDir(), store.AllowExistingRoot())
	require.NoError(t, err)

	rec, err := podevents.NewRecorder(podevents.DefaultConfig())
	require.NoError(t, err)

	require.NoError(t, rec.Start(ctx, rt, s.Writer))
	ctxCancel()

	stopCtx, cancel := stopTimeout(t)
	defer cancel()
	require.NoError(t, rec.Stop(stopCtx))
}

// readRecords reads multi-doc YAML events from an artifact file.
func readRecords(t *testing.T, s store.Store, path string) []corev1.Event {
	t.Helper()
	rc, err := s.Open(path)
	require.NoError(t, err)
	defer rc.Close() //nolint:errcheck

	data, err := io.ReadAll(rc)
	require.NoError(t, err)

	var records []corev1.Event
	for _, doc := range splitYAMLDocs(data) {
		if len(doc) == 0 {
			continue
		}
		var rec corev1.Event
		require.NoError(t, yaml.Unmarshal(doc, &rec))
		records = append(records, rec)
	}
	return records
}

// splitYAMLDocs splits multi-doc YAML (separated by "---\n") into individual documents.
func splitYAMLDocs(data []byte) [][]byte {
	var docs [][]byte
	var current []byte
	for _, line := range splitLines(data) {
		if string(line) == "---" {
			if len(current) > 0 {
				docs = append(docs, current)
			}
			current = nil
			continue
		}
		current = append(current, line...)
		current = append(current, '\n')
	}
	if len(current) > 0 {
		docs = append(docs, current)
	}
	return docs
}

func splitLines(data []byte) [][]byte {
	var lines [][]byte
	start := 0
	for i := range data {
		if data[i] == '\n' {
			lines = append(lines, data[start:i])
			start = i + 1
		}
	}
	if start < len(data) {
		lines = append(lines, data[start:])
	}
	return lines
}
