//go:build e2e

package injector_test

import (
	"context"
	"testing"
	"time"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	k8sruntime "k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
	k8sclient "sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/protocol-security/kurtosis-chaos/chaos"
	"github.com/protocol-security/kurtosis-chaos/internal/client"
	"github.com/protocol-security/kurtosis-chaos/internal/injector"
	"github.com/protocol-security/kurtosis-chaos/runtime"
	"github.com/protocol-security/kurtosis-chaos/testutil"
	"github.com/protocol-security/kurtosis-chaos/testutil/e2e"
	"github.com/protocol-security/kurtosis-chaos/value"
)

func buildBenignStressWorkflow(
	t *testing.T,
	ctx context.Context,
	rt runtime.Reader,
	name string,
	dur time.Duration,
) *v1alpha1.Workflow {
	t.Helper()
	zeroPercent, err := value.NewPercent(0)
	require.NoError(t, err)
	tmpl := chaos.NewTemplateConfig(name+"-template",
		value.NewDuration(dur),
		chaos.NewStressCPU(
			chaos.SelectByNames("server-1"),
			chaos.CPUStress{
				Workers:     value.NewValue[uint](1),
				LoadPercent: zeroPercent,
			},
		),
	)

	builder := chaos.NewWorkflowConfigBuilder().AddTemplate(tmpl)
	require.NoError(t, builder.Err())
	cfg, err := builder.Build(name, v1alpha1.TypeSerial)
	require.NoError(t, err)
	wf, err := cfg.Generate(ctx, rt)
	require.NoError(t, err)
	return wf
}

func TestPollingInjector_E2E(t *testing.T) {
	ec := e2e.NewE2EContext(t, e2e.WithTimeout(5*time.Minute))
	ctx := ec.Ctx()

	enclaveName := "injector-e2e"
	pkgConfig := testutil.NewPackageConfig(testutil.WithServer("server-1"))

	_, err := e2e.SetupKurtosisClient(
		t, ec,
		pkgConfig.AsKurtosisConfig(enclaveName),
		e2e.WithStartPackage(),
	)
	require.NoError(t, err)

	kubeConfigPath := client.ResolveConfigPath("")
	restCfg, err := clientcmd.BuildConfigFromFlags("", kubeConfigPath)
	require.NoError(t, err)

	scheme := k8sruntime.NewScheme()
	require.NoError(t, v1alpha1.AddToScheme(scheme))
	require.NoError(t, corev1.AddToScheme(scheme))

	k8sClient, err := k8sclient.New(restCfg, k8sclient.Options{Scheme: scheme})
	require.NoError(t, err)

	clientset, err := kubernetes.NewForConfig(restCfg)
	require.NoError(t, err)

	e2eClient := client.NewClient(k8sClient)
	rt := runtime.NewReader(enclaveName, k8sClient, clientset)

	time.Sleep(5 * time.Second)

	t.Run("abort", func(t *testing.T) {
		wf := buildBenignStressWorkflow(t, ctx, rt, "abort-stress", 60*time.Second)

		inj := injector.NewPollingInjector(e2eClient, injector.WithPollInterval(1*time.Second))

		type result struct {
			wf  *v1alpha1.Workflow
			err error
		}
		resCh := make(chan result, 1)
		go func() {
			wf, err := inj.Inject(ctx, wf)
			resCh <- result{wf, err}
		}()

		ns, name := wf.Namespace, wf.Name

		require.Eventually(t, func() bool {
			wf, err := e2eClient.GetWorkflow(ctx, ns, name)
			if err != nil {
				return false
			}
			st := client.ExtractStatus(wf)
			return st.Phase == client.PhaseRunning
		}, 30*time.Second, 1*time.Second, "workflow should reach running phase")

		require.NoError(t, e2eClient.AbortWorkflow(ctx, ns, name))

		select {
		case res := <-resCh:
			require.ErrorIs(t, res.err, injector.ErrWorkflowAborted)
			require.NotNil(t, res.wf, "workflow should be returned on abort")
		case <-time.After(30 * time.Second):
			t.Fatal("timed out waiting for Inject to return after abort")
		}
	})

	t.Run("complete", func(t *testing.T) {
		wf := buildBenignStressWorkflow(t, ctx, rt, "complete-stress", 10*time.Second)

		inj := injector.NewPollingInjector(
			e2eClient,
			injector.WithPollInterval(1*time.Second),
			injector.WithDeadlinePadding(60*time.Second),
		)

		start := time.Now()
		result, err := inj.Inject(ctx, wf)
		elapsed := time.Since(start)

		require.NoError(t, err)
		require.NotNil(t, result)
		require.Less(t, elapsed, 30*time.Second,
			"should complete via polling, not wait for the padded deadline")
	})

	t.Run("context_cancel", func(t *testing.T) {
		wf := buildBenignStressWorkflow(t, ctx, rt, "cancel-stress", 60*time.Second)

		inj := injector.NewPollingInjector(e2eClient, injector.WithPollInterval(1*time.Second))

		cancelCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()

		start := time.Now()
		_, err := inj.Inject(cancelCtx, wf)
		elapsed := time.Since(start)

		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Less(t, elapsed, 30*time.Second,
			"should return when context expires, not wait for workflow deadline")

		ns, name := wf.Namespace, wf.Name
		require.Eventually(t, func() bool {
			wf, sErr := e2eClient.GetWorkflow(ctx, ns, name)
			if sErr != nil {
				return false
			}
			st := client.ExtractStatus(wf)
			return st.Phase == client.PhaseAborted
		}, 30*time.Second, 1*time.Second, "workflow should be aborted in cluster")
	})
}
