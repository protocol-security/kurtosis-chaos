package client

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Masterminds/semver/v3"
	"github.com/sirupsen/logrus"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/protocol-security/kurtosis-chaos/logging"
)

var (
	// ErrNoChaosMeshPods indicates that no Chaos Mesh pods were found.
	ErrNoChaosMeshPods = errors.New("no chaos-mesh pods found in chaos-mesh namespace")

	// ErrMissingVersionLabel indicates the pod is missing the version label.
	ErrMissingVersionLabel = errors.New("chaos-mesh pod missing app.kubernetes.io/version label")

	// ErrChaosMeshNotInstalled indicates Chaos Mesh is not installed in the cluster.
	ErrChaosMeshNotInstalled = errors.New("chaos mesh is not installed")

	// ErrIncompatibleVersions indicates K8s and Chaos Mesh versions are incompatible.
	ErrIncompatibleVersions = errors.New("incompatible kubernetes and chaos mesh versions")

	// ErrUnknownChaosMeshVersion indicates that the detected Chaos Mesh version is not in the
	// known support matrix.
	ErrUnknownChaosMeshVersion = errors.New("unknown chaos-mesh version")

	// versionSupportMatrix maps chaos-mesh versions to kubernetes versions that are supported.
	// See https://chaos-mesh.org/supported-releases/
	versionSupportMatrix = map[string][]string{
		"2.7": {"1.26", "1.27", "1.28"},
		"2.6": {"1.20", "1.21", "1.22", "1.23", "1.24", "1.25", "1.26", "1.27", "1.28"},
	}
)

// Info contains cluster and Chaos Mesh metadata.
type Info struct {
	KubeVersion        string
	ChaosMeshVersion   string
	VersionsCompatible bool
	ChaosMeshInstalled bool
	ChaosMeshNamespace string
	KubeConfigPath     string
}

// Validate checks that Chaos Mesh is installed and version-compatible.
func (i Info) Validate() error {
	if !i.ChaosMeshInstalled {
		return fmt.Errorf("%w in namespace %s", ErrChaosMeshNotInstalled, i.ChaosMeshNamespace)
	}
	if !i.VersionsCompatible {
		return fmt.Errorf(
			"%w: k8s %s, chaos-mesh %s",
			ErrIncompatibleVersions, i.KubeVersion, i.ChaosMeshVersion,
		)
	}
	return nil
}

// GatherInfo probes the cluster for Kubernetes and Chaos Mesh versions and returns an [Info]
// describing what was found.
func GatherInfo(ctx context.Context, clientset kubernetes.Interface, namespace string) (Info, error) {
	kubeVersion, err := getKubeVersion(clientset)
	if err != nil {
		return Info{}, fmt.Errorf("failed to get kubernetes version: %w", err)
	}

	chaosMeshVersion, chaosMeshInstalled, err := getChaosMeshInfo(ctx, clientset, namespace)
	if err != nil {
		return Info{}, fmt.Errorf("failed to get chaos mesh info: %w", err)
	}

	var isCompatible bool
	if chaosMeshInstalled && chaosMeshVersion != nil {
		compatible, err := isVersionCompatible(kubeVersion, chaosMeshVersion)
		if err != nil {
			logging.G(ctx).WithError(err).Warn("unable to determine version compatibility")
		} else {
			isCompatible = compatible
		}
	}

	info := Info{
		KubeVersion:        kubeVersion.String(),
		VersionsCompatible: isCompatible,
		ChaosMeshInstalled: chaosMeshInstalled,
		ChaosMeshNamespace: namespace,
	}
	if chaosMeshVersion != nil {
		info.ChaosMeshVersion = chaosMeshVersion.String()
	}
	return info, nil
}

func getChaosMeshInfo(
	ctx context.Context, clientset kubernetes.Interface, namespace string,
) (version *semver.Version, installed bool, err error) {
	log := logging.G(ctx).WithFields(logrus.Fields{
		logging.ModuleKey: "chaosmesh",
		logging.MethodKey: "getChaosMeshInfo",
	})

	required := map[string]bool{
		"chaos-controller-manager": false,
		"chaos-daemon":             false,
		"chaos-dashboard":          false,
		"chaos-dns-server":         false,
	}

	podList, err := clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		log.WithError(err).Error("failed to list chaos-mesh pods")
		return nil, false, fmt.Errorf("listing chaos-mesh pods: %w", err)
	}

	if len(podList.Items) == 0 {
		log.Debug("no chaos-mesh pods found")
		return nil, false, nil
	}

	for i := range podList.Items {
		pod := &podList.Items[i]
		if pod.Status.Phase != corev1.PodRunning {
			continue
		}
		for component := range required {
			if strings.Contains(pod.Name, component) {
				required[component] = true
				if version == nil {
					if v := pod.Labels["app.kubernetes.io/version"]; v != "" {
						if parsed, parseErr := semver.NewVersion(v); parseErr != nil {
							log.WithError(parseErr).Debug("ignoring malformed version label")
						} else {
							version = parsed
						}
					}
				}
				break
			}
		}
	}

	installed = true
	for component, running := range required {
		if !running {
			log.WithField(logging.ComponentKey, component).Debug("required component not running")
			installed = false
			break
		}
	}

	if installed {
		log.Debug("all chaos-mesh components running")
	}

	return version, installed, nil
}

func getKubeVersion(clientset kubernetes.Interface) (*semver.Version, error) {
	serverVersion, err := clientset.Discovery().ServerVersion()
	if err != nil {
		return nil, fmt.Errorf("getting server version: %w", err)
	}
	version, err := semver.NewVersion(serverVersion.String())
	if err != nil {
		return nil, fmt.Errorf("parsing server version: %w", err)
	}
	return version, nil
}

// isVersionCompatible checks if the given Kubernetes and Chaos Mesh versions are compatible
// according to the official Chaos Mesh support matrix.
func isVersionCompatible(kubeVersion, chaosMeshVersion *semver.Version) (bool, error) {
	cmKey := fmt.Sprintf("%d.%d", chaosMeshVersion.Major(), chaosMeshVersion.Minor())
	supportedVersions, ok := versionSupportMatrix[cmKey]
	if !ok {
		return false, fmt.Errorf("%w: %s", ErrUnknownChaosMeshVersion, chaosMeshVersion)
	}

	kubeKey := fmt.Sprintf("%d.%d", kubeVersion.Major(), kubeVersion.Minor())
	return slices.Contains(supportedVersions, kubeKey), nil
}
