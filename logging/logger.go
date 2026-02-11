package logging

import (
	"context"
	"io"
	"os"

	"github.com/sirupsen/logrus"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
)

// Standard field keys for consistent logging across the codebase.
const (
	ModuleKey    = "module"
	ComponentKey = "component"
	DurationKey  = "duration"
	WorkflowKey  = "workflow"
	EnclaveKey   = "enclave"
	MethodKey    = "method"
	NamespaceKey = "namespace"
	MetricKey    = "metric"
	PodKey       = "pod"
	ServiceKey   = "service"
)

// L is the default logger entry. Use G(ctx) when context is available.
var L *logrus.Entry

// G retrieves the logger from the context.
// If no logger is in the context, returns the default logger L.
func G(ctx context.Context) *logrus.Entry {
	if logger, ok := ctx.Value(loggerKey{}).(*logrus.Entry); ok {
		return logger
	}
	return L
}

func init() {
	log.SetLogger(zap.New(zap.WriteTo(os.Stdout), zap.UseDevMode(true)))

	defaultLogger := logrus.New()
	defaultLogger.SetLevel(logrus.InfoLevel)
	defaultLogger.SetFormatter(&logrus.TextFormatter{
		FullTimestamp:          true,
		TimestampFormat:        "2006-01-02 15:04:05",
		ForceColors:            true,
		DisableLevelTruncation: true,
	})
	defaultLogger.SetOutput(os.Stdout)
	L = logrus.NewEntry(defaultLogger)
}

type loggerKey struct{}

func CreateNewLogger(opts ...Option) (*logrus.Logger, error) {
	opt := resolveOptions(opts...)

	logger := logrus.New()
	logger.SetLevel(opt.logLevel)
	logger.SetFormatter(&logrus.TextFormatter{
		FullTimestamp:          true,
		TimestampFormat:        "2006-01-02 15:04:05",
		ForceColors:            true,
		DisableLevelTruncation: true,
	})

	switch {
	case opt.output != nil:
		logger.SetOutput(io.MultiWriter(os.Stdout, opt.output))
	case opt.outputPath != nil:
		logWriter, err := os.OpenFile(
			*opt.outputPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600,
		)
		if err != nil {
			return nil, err
		}
		logger.SetOutput(io.MultiWriter(os.Stdout, logWriter))
	default:
		logger.SetOutput(os.Stdout)
	}

	return logger, nil
}

// WithLogLevel sets the log level used by the logger.
func WithLogLevel(level logrus.Level) Option {
	return func(opts *options) {
		opts.logLevel = level
	}
}

// WithOutputPath sets an optional output file path for the logger.
func WithOutputPath(path string) Option {
	return func(opts *options) {
		opts.outputPath = &path
	}
}

// WithOutput sets an io.Writer that receives a copy of all log output alongside stdout.
func WithOutput(w io.Writer) Option {
	return func(opts *options) {
		opts.output = w
	}
}

// Option configures a logger created by CreateNewLogger.
type Option func(*options)

type options struct {
	outputPath *string
	output     io.Writer
	logLevel   logrus.Level
}

func resolveOptions(opts ...Option) options {
	resolved := options{logLevel: logrus.InfoLevel}
	for _, fn := range opts {
		fn(&resolved)
	}
	return resolved
}

// WithLogger adds the logger to the context.
func WithLogger(ctx context.Context, logger *logrus.Entry) context.Context {
	return context.WithValue(ctx, loggerKey{}, logger)
}
