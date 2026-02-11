package podlog_test

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/rest"

	"github.com/protocol-security/kurtosis-chaos/artifact/collectors/podlog"
	"github.com/protocol-security/kurtosis-chaos/internal/store"
	"github.com/protocol-security/kurtosis-chaos/logging"
	"github.com/protocol-security/kurtosis-chaos/runtime"
	runtimefake "github.com/protocol-security/kurtosis-chaos/runtime/fake"
)

// roundTripFunc adapts a function to http.RoundTripper.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func requestFromBody(body io.ReadCloser) *rest.Request {
	transport := roundTripFunc(
		func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       body,
				Header:     make(http.Header),
				Request:    req,
			}, nil
		},
	)
	httpClient := &http.Client{Transport: transport}
	baseURL := &url.URL{Scheme: "http", Host: "fake"}
	rc, _ := rest.NewRESTClient( //nolint:errcheck // fake client never fails
		baseURL, "", rest.ClientContentConfig{}, nil, httpClient,
	)
	return rc.Get()
}

// pipeRuntime wraps a fake runtime, overriding GetLogs to return controllable streams.
type pipeRuntime struct {
	runtime.Reader
	mu       sync.Mutex
	calls    int
	streamFn func(call int) io.ReadCloser
}

func (r *pipeRuntime) GetLogs(_ string, _ *corev1.PodLogOptions) *rest.Request {
	r.mu.Lock()
	call := r.calls
	r.calls++
	r.mu.Unlock()
	return requestFromBody(r.streamFn(call))
}

func recorderContext(t *testing.T) context.Context {
	t.Helper()
	logger, err := logging.CreateNewLogger(logging.WithLogLevel(logrus.ErrorLevel))
	require.NoError(t, err)
	return logging.WithLogger(context.Background(), logger.WithField("test", t.Name()))
}

func stopTimeout(t *testing.T) (context.Context, context.CancelFunc) {
	t.Helper()
	return context.WithTimeout(context.Background(), 5*time.Second)
}

func TestRecorderStreamsUntilCancel(t *testing.T) {
	t.Parallel()
	ctx := recorderContext(t)

	pod := runtimefake.CreateTestPod("pod-1", "test-ns")
	base := runtimefake.NewRuntime("test-ns", runtimefake.WithPods(pod))

	pr, pw := io.Pipe()
	rt := &pipeRuntime{
		Reader: base,
		streamFn: func(call int) io.ReadCloser {
			if call == 0 {
				return pr
			}
			r, _ := io.Pipe()
			return r
		},
	}

	s, err := store.NewDiskStore(t.TempDir(), store.AllowExistingRoot())
	require.NoError(t, err)

	rec, err := podlog.NewPodLogger(podlog.DefaultConfig())
	require.NoError(t, err)

	require.NoError(t, rec.Start(ctx, rt, s.Writer))

	_, err = pw.Write([]byte("2024-01-01T00:00:01.000Z line 1\n2024-01-01T00:00:02.000Z line 2\n"))
	require.NoError(t, err)
	time.Sleep(50 * time.Millisecond)

	stopCtx, cancel := stopTimeout(t)
	defer cancel()
	require.NoError(t, rec.Stop(stopCtx))

	rc, err := s.Open("pod-1-main-0.log")
	require.NoError(t, err)
	data, err := io.ReadAll(rc)
	require.NoError(t, err)
	require.NoError(t, rc.Close())
	assert.Equal(t, "2024-01-01T00:00:01.000Z line 1\n2024-01-01T00:00:02.000Z line 2\n", string(data))
}

func TestRecorderReconnectsAfterStreamBreak(t *testing.T) {
	t.Parallel()
	ctx := recorderContext(t)

	pod := runtimefake.CreateTestPod("pod-1", "test-ns")
	base := runtimefake.NewRuntime("test-ns", runtimefake.WithPods(pod))

	pr1, pw1 := io.Pipe()
	pr2, pw2 := io.Pipe()
	rt := &pipeRuntime{
		Reader: base,
		streamFn: func(call int) io.ReadCloser {
			switch call {
			case 0:
				return pr1
			case 1:
				return pr2
			default:
				r, _ := io.Pipe()
				return r
			}
		},
	}

	s, err := store.NewDiskStore(t.TempDir(), store.AllowExistingRoot())
	require.NoError(t, err)

	rec, err := podlog.NewPodLogger(podlog.DefaultConfig())
	require.NoError(t, err)

	require.NoError(t, rec.Start(ctx, rt, s.Writer))

	_, err = pw1.Write([]byte("2024-01-01T00:00:01.000Z first\n"))
	require.NoError(t, err)
	require.NoError(t, pw1.Close())

	time.Sleep(100 * time.Millisecond)

	_, err = pw2.Write([]byte("2024-01-01T00:00:02.000Z second\n"))
	require.NoError(t, err)
	time.Sleep(50 * time.Millisecond)

	stopCtx, cancel := stopTimeout(t)
	defer cancel()
	require.NoError(t, rec.Stop(stopCtx))

	rc0, err := s.Open("pod-1-main-0.log")
	require.NoError(t, err)
	data0, err := io.ReadAll(rc0)
	require.NoError(t, err)
	require.NoError(t, rc0.Close())
	assert.Equal(t, "2024-01-01T00:00:01.000Z first\n", string(data0))

	rc1, err := s.Open("pod-1-main-1.log")
	require.NoError(t, err)
	data1, err := io.ReadAll(rc1)
	require.NoError(t, err)
	require.NoError(t, rc1.Close())
	assert.Equal(t, "2024-01-01T00:00:02.000Z second\n", string(data1))
}

func TestRecorderContextCancellation(t *testing.T) {
	t.Parallel()
	ctx, ctxCancel := context.WithCancel(recorderContext(t))

	pod := runtimefake.CreateTestPod("pod-1", "test-ns")
	base := runtimefake.NewRuntime("test-ns", runtimefake.WithPods(pod))

	rt := &pipeRuntime{
		Reader: base,
		streamFn: func(_ int) io.ReadCloser {
			r, _ := io.Pipe()
			return r
		},
	}

	s, err := store.NewDiskStore(t.TempDir(), store.AllowExistingRoot())
	require.NoError(t, err)

	rec, err := podlog.NewPodLogger(podlog.DefaultConfig())
	require.NoError(t, err)

	require.NoError(t, rec.Start(ctx, rt, s.Writer))
	ctxCancel()

	stopCtx, cancel := stopTimeout(t)
	defer cancel()
	require.NoError(t, rec.Stop(stopCtx))
}

func TestRecorderNoPods(t *testing.T) {
	t.Parallel()
	ctx := recorderContext(t)

	base := runtimefake.NewRuntime("test-ns")
	s, err := store.NewDiskStore(t.TempDir(), store.AllowExistingRoot())
	require.NoError(t, err)

	rec, err := podlog.NewPodLogger(podlog.DefaultConfig())
	require.NoError(t, err)

	require.NoError(t, rec.Start(ctx, base, s.Writer))
	require.NoError(t, rec.Stop(context.Background()))
}
