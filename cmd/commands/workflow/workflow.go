package workflow

import (
	"fmt"
	"io"
	"time"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	"github.com/urfave/cli/v2"
	corev1 "k8s.io/api/core/v1"
	k8sruntime "k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/clientcmd"
	k8sclient "sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/protocol-security/kurtosis-chaos/internal/client"
	"github.com/protocol-security/kurtosis-chaos/logging"
)

// NewCommand returns the workflow CLI command with list and abort subcommands.
func NewCommand() *cli.Command {
	return &cli.Command{
		Name:  "workflow",
		Usage: "manage chaos-mesh workflows",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "kubeconfig",
				Aliases: []string{"k"},
				Usage:   "path to kubeconfig file",
				EnvVars: []string{"KUBECONFIG"},
			},
			&cli.StringFlag{
				Name:  "namespace",
				Usage: "chaos-mesh namespace",
			},
			&cli.StringFlag{
				Name:     "enclave-name",
				Aliases:  []string{"e"},
				Usage:    "kurtosis enclave name",
				Required: true,
			},
		},
		Subcommands: []*cli.Command{
			newListCommand(),
			newAbortCommand(),
		},
	}
}

func newListCommand() *cli.Command {
	return &cli.Command{
		Name:   "list",
		Usage:  "list chaos-mesh workflows in an enclave namespace",
		Action: runList,
	}
}

func newAbortCommand() *cli.Command {
	return &cli.Command{
		Name:      "abort",
		Usage:     "abort a running chaos-mesh workflow",
		ArgsUsage: "<workflow-name>",
		Action:    runAbort,
	}
}

func runList(c *cli.Context) error {
	ctx := c.Context
	log := logging.G(ctx).WithField(logging.ComponentKey, "workflow")
	log.Debug("connecting to cluster")

	kc, err := newChaosClient(c)
	if err != nil {
		return err
	}

	ns := enclaveNamespace(c.String("enclave-name"))
	workflows, err := kc.ListWorkflows(ctx, ns)
	if err != nil {
		return fmt.Errorf("listing workflows: %w", err)
	}

	printWorkflowList(c.App.Writer, workflows)
	return nil
}

func runAbort(c *cli.Context) error {
	name := c.Args().First()
	if name == "" {
		return fmt.Errorf("workflow name is required")
	}

	ctx := c.Context
	log := logging.G(ctx).WithField(logging.ComponentKey, "workflow")
	log.Debug("connecting to cluster")

	kc, err := newChaosClient(c)
	if err != nil {
		return err
	}

	ns := enclaveNamespace(c.String("enclave-name"))

	if _, err := kc.GetWorkflow(ctx, ns, name); err != nil {
		return fmt.Errorf("workflow %q not found in namespace %q: %w", name, ns, err)
	}

	if err := kc.AbortWorkflow(ctx, ns, name); err != nil {
		return fmt.Errorf("aborting workflow: %w", err)
	}

	fmt.Fprintf(c.App.Writer, "Workflow %q in namespace %q aborted\n", name, ns)
	return nil
}

func newChaosClient(c *cli.Context) (*client.Client, error) {
	kubePath := client.ResolveConfigPath(c.String("kubeconfig"))
	restCfg, err := clientcmd.BuildConfigFromFlags("", kubePath)
	if err != nil {
		return nil, fmt.Errorf("building kubeconfig: %w", err)
	}

	scheme := k8sruntime.NewScheme()
	if err := v1alpha1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("adding chaos mesh scheme: %w", err)
	}
	if err := corev1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("adding core scheme: %w", err)
	}

	k8sClient, err := k8sclient.New(restCfg, k8sclient.Options{Scheme: scheme})
	if err != nil {
		return nil, fmt.Errorf("creating k8s client: %w", err)
	}

	return client.NewClient(k8sClient), nil
}

func enclaveNamespace(name string) string {
	return "kt-" + name
}

//nolint:errcheck // CLI output
func printWorkflowList(w io.Writer, wfs []v1alpha1.Workflow) {
	if len(wfs) == 0 {
		fmt.Fprintln(w, "No workflows found.")
		return
	}

	fmt.Fprintf(w, "%-40s %-14s %s\n", "NAME", "STATUS", "DURATION")
	for i := range wfs {
		st := client.ExtractStatus(&wfs[i])
		dur := workflowDuration(&wfs[i], st)
		fmt.Fprintf(w, "%-40s %-14s %s\n", wfs[i].Name, st.Phase, dur)
	}
}

func workflowDuration(wf *v1alpha1.Workflow, st client.WorkflowStatus) string {
	if st.StartTime == nil {
		return "-"
	}
	end := time.Now()
	if st.EndTime != nil {
		end = st.EndTime.Time
	}
	return end.Sub(st.StartTime.Time).Truncate(time.Second).String()
}
