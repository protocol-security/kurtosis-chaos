package podlog

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"golang.org/x/time/rate"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/protocol-security/kurtosis-chaos/artifact"
	"github.com/protocol-security/kurtosis-chaos/logging"
	"github.com/protocol-security/kurtosis-chaos/registry"
	"github.com/protocol-security/kurtosis-chaos/runtime"
)

const (
	fileSuffix = ".log"
	// retryInterval controls the steady-state retry rate after the initial burst is exhausted.
	retryInterval = 20 * time.Second
	// retryBurst allows this many immediate retries before the rate limiter kicks in.
	retryBurst = 2
)

func fileName(podName, containerName string, index int) string {
	return fmt.Sprintf("%s-%s-%d%s", podName, containerName, index, fileSuffix)
}

// NewPodLogger creates a PodLogger from config.
func NewPodLogger(_ Config) (artifact.Collector, error) {
	return &PodLogger{}, nil
}

func init() {
	artifact.MustRegister(
		registry.Info{
			Name:        CollectorName,
			Description: collectorDescription,
			Tags:        []string{artifact.DefaultCollectorTag},
		},
		DefaultConfig,
		NewPodLogger,
	)
}

// PodLogger streams logs from all containers discovered at startup. Start launches the
// streaming goroutines; Stop cancels and waits for them to drain.
type PodLogger struct {
	writers []*containerLogWriter
	cancel  context.CancelFunc
	done    chan struct{}
	err     error
}

// Start discovers containers and fans out a streaming goroutine per container in the
// background.
func (p *PodLogger) Start(ctx context.Context, rt runtime.Reader, wf artifact.WriterFactory) error {
	ctx, p.cancel = context.WithCancel(ctx)
	p.done = make(chan struct{})
	go func() {
		defer close(p.done)
		p.err = p.run(ctx, rt, wf)
	}()
	return nil
}

// Stop cancels all container streams and waits for them to drain or the deadline to expire.
func (p *PodLogger) Stop(ctx context.Context) error {
	p.cancel()
	select {
	case <-p.done:
		return p.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// run discovers containers and fans out a streaming goroutine per container. Blocks until
// all goroutines exit (triggered by context cancellation). A shutdown watcher goroutine
// closes active streams so the scanners unblock.
func (p *PodLogger) run(ctx context.Context, rt runtime.Reader, wf artifact.WriterFactory) error {
	log := logging.G(ctx).WithField(logging.ModuleKey, "pod-log-recorder")

	pods, err := rt.ListPods(ctx, metav1.ListOptions{})
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return fmt.Errorf("list pods: %w", err)
	}

	for i := range pods.Items {
		for j := range pods.Items[i].Spec.Containers {
			p.writers = append(p.writers, &containerLogWriter{
				podName:       pods.Items[i].Name,
				containerName: pods.Items[i].Spec.Containers[j].Name,
			})
		}
	}

	if len(p.writers) == 0 {
		log.Debug("no containers discovered")
		return nil
	}

	log.WithField("count", len(p.writers)).Debug("streaming container logs")

	drainDone := make(chan struct{})
	go func() {
		<-ctx.Done()
		for _, w := range p.writers {
			w.closeStream()
		}
		close(drainDone)
	}()

	var mu sync.Mutex
	var errs []error
	var wg sync.WaitGroup
	for _, w := range p.writers {
		wg.Add(1)
		go func(w *containerLogWriter) {
			defer wg.Done()
			if err := w.stream(ctx, rt, wf); err != nil && ctx.Err() == nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
			}
		}(w)
	}
	wg.Wait()
	<-drainDone
	return errors.Join(errs...)
}

// containerLogWriter streams logs for a single container, reconnecting with SinceTime on
// stream breaks.
type containerLogWriter struct {
	podName       string
	containerName string
	mu            sync.Mutex
	activeStream  io.ReadCloser
}

func (c *containerLogWriter) stream(
	ctx context.Context, rt runtime.Reader, wf artifact.WriterFactory,
) error {
	limiter := rate.NewLimiter(rate.Every(retryInterval), retryBurst)
	var lastTS time.Time
	index := 0

	for {
		if ctx.Err() != nil {
			return nil
		}
		if err := limiter.Wait(ctx); err != nil {
			return nil
		}

		writer, err := wf(fileName(c.podName, c.containerName, index))
		if err != nil {
			return fmt.Errorf("create writer for %s/%s: %w", c.podName, c.containerName, err)
		}

		opts := &v1.PodLogOptions{
			Container:  c.containerName,
			Follow:     true,
			Timestamps: true,
		}
		if !lastTS.IsZero() {
			st := metav1.NewTime(lastTS.Truncate(time.Second))
			opts.SinceTime = &st
		}

		stream, err := rt.GetLogs(c.podName, opts).Stream(ctx)
		if err != nil {
			writer.Close() //nolint:errcheck,gosec // best-effort cleanup on stream error
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("get log stream for %s/%s: %w", c.podName, c.containerName, err)
		}

		c.setStream(stream)
		lastTS = copyAndTrack(writer, stream)
		c.setStream(nil)
		stream.Close() //nolint:errcheck,gosec // stream already broke; closing is best-effort
		writer.Close() //nolint:errcheck,gosec // file rotated on reconnect; close is best-effort

		if ctx.Err() != nil {
			return nil
		}
		index++
	}
}

// copyAndTrack reads log lines from the stream, writes them to w, and returns the last
// timestamp seen (for SinceTime on reconnect).
func copyAndTrack(w io.Writer, r io.Reader) time.Time {
	var lastTS time.Time
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := scanner.Bytes()
		if ts, ok := parseTimestamp(line); ok {
			lastTS = ts
		}
		w.Write(line)    //nolint:errcheck,gosec // write errors are non-fatal for log streaming
		w.Write(newline) //nolint:errcheck,gosec // write errors are non-fatal for log streaming
	}
	return lastTS
}

var newline = []byte{'\n'}

// parseTimestamp extracts the RFC3339Nano timestamp prefix from a kubelet log line. Kubelet
// log lines with Timestamps: true are formatted as "<RFC3339Nano> <message>".
func parseTimestamp(line []byte) (time.Time, bool) {
	idx := bytes.IndexByte(line, ' ')
	if idx == -1 {
		return time.Time{}, false
	}
	ts, err := time.Parse(time.RFC3339Nano, string(line[:idx]))
	if err != nil {
		return time.Time{}, false
	}
	return ts, true
}

func (c *containerLogWriter) setStream(s io.ReadCloser) {
	c.mu.Lock()
	c.activeStream = s
	c.mu.Unlock()
}

func (c *containerLogWriter) closeStream() {
	c.mu.Lock()
	if c.activeStream != nil {
		c.activeStream.Close() //nolint:errcheck,gosec // best-effort cleanup during shutdown
	}
	c.mu.Unlock()
}
