package main

import (
	"context"
	"fmt"
	"os"

	"github.com/sirupsen/logrus"
	"github.com/urfave/cli/v2"

	"github.com/protocol-security/kurtosis-chaos/cmd/commands/session"
	"github.com/protocol-security/kurtosis-chaos/cmd/commands/version"
	"github.com/protocol-security/kurtosis-chaos/cmd/commands/workflow"
	"github.com/protocol-security/kurtosis-chaos/logging"
)

func main() {
	app := &cli.App{
		Name:  "kurtosis-chaos",
		Usage: "chaos engineering toolkit for kurtosis",
		Description: `orchestrate chaos experiments on kurtosis enclaves

create enclaves, inject chaos-mesh workflows, monitor health metrics, and collect artifacts`,
		Version: "0.5.0",

		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "log-level",
				Aliases: []string{"l"},
				Value:   "info",
				Usage:   "log level (trace|debug|info|warn|error)",
				EnvVars: []string{"KC_LOG_LEVEL"},
			},
		},

		Before: func(c *cli.Context) error {
			level, err := logrus.ParseLevel(c.String("log-level"))
			if err != nil {
				return fmt.Errorf("invalid log level: %w", err)
			}

			logger, err := logging.CreateNewLogger(logging.WithLogLevel(level))
			if err != nil {
				return fmt.Errorf("failed to create logger: %w", err)
			}

			ctx := logging.WithLogger(c.Context, logger.WithField(logging.ModuleKey, "cli"))
			c.Context = ctx
			return nil
		},

		Commands: []*cli.Command{
			version.NewCommand(),
			workflow.NewCommand(),
			session.NewCommand(),
		},
	}

	if err := app.RunContext(context.Background(), os.Args); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
