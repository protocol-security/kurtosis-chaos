// Package client wraps Chaos Mesh workflow resources with a typed Go client and provides cluster
// version compatibility checks.
//
// [ChaosReader] and [ChaosWriter] define read and write access to workflows; [ChaosClient]
// composes both. [Client] implements [ChaosClient] using a controller-runtime k8s client.
//
// [GatherInfo] probes the cluster for Kubernetes and Chaos Mesh versions, returning an [Info]
// that can be validated against the official support matrix. [ResolveConfigPath] picks the
// kubeconfig path from an explicit flag, KUBECONFIG, or ~/.kube/config.
package client
