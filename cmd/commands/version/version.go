package version

import (
	"context"
	"fmt"
	"io"

	"github.com/urfave/cli/v2"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/protocol-security/kurtosis-chaos/internal/client"
	"github.com/protocol-security/kurtosis-chaos/logging"
)

// NewCommand returns the version CLI command.
func NewCommand() *cli.Command {
	return &cli.Command{
		Name:  "version",
		Usage: "check chaos-mesh and kubernetes versions",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "kubeconfig",
				Aliases: []string{"k"},
				Usage:   "path to kubeconfig file",
				EnvVars: []string{"KUBECONFIG"},
			},
			&cli.StringFlag{
				Name:    "namespace",
				Aliases: []string{"n"},
				Usage:   "chaos-mesh namespace",
			},
		},
		Action: runVersionCheck,
	}
}

func runVersionCheck(c *cli.Context) error {
	ctx := c.Context
	log := logging.G(ctx).WithField(logging.ComponentKey, "version")
	log.Debug("connecting to cluster")

	kubePath := client.ResolveConfigPath(c.String("kubeconfig"))
	restCfg, err := clientcmd.BuildConfigFromFlags("", kubePath)
	if err != nil {
		return fmt.Errorf("building kubeconfig: %w", err)
	}

	clientset, err := kubernetes.NewForConfig(restCfg)
	if err != nil {
		return fmt.Errorf("creating kubernetes client: %w", err)
	}

	namespace := c.String("namespace")
	if namespace == "" {
		namespace = "chaos-mesh"
	}

	info, err := client.GatherInfo(context.Background(), clientset, namespace)
	if err != nil {
		return fmt.Errorf("gathering cluster info: %w", err)
	}

	info.KubeConfigPath = kubePath
	printInfo(c.App.Writer, info)
	return nil
}

//nolint:errcheck // CLI output
func printInfo(w io.Writer, info client.Info) {
	fmt.Fprintf(w, "Kubeconfig:           %s\n", info.KubeConfigPath)
	fmt.Fprintf(w, "Kubernetes version:   %s\n", info.KubeVersion)
	fmt.Fprintf(w, "Chaos Mesh installed: %t\n", info.ChaosMeshInstalled)
	if info.ChaosMeshInstalled {
		fmt.Fprintf(w, "Chaos Mesh version:   %s\n", info.ChaosMeshVersion)
		fmt.Fprintf(w, "Chaos Mesh namespace: %s\n", info.ChaosMeshNamespace)
	}
	fmt.Fprintf(w, "Versions compatible:  %t\n", info.VersionsCompatible)
}
