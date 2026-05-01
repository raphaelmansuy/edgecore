package platform

import (
	"os"

	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	ctrl "sigs.k8s.io/controller-runtime"
)

// KubeConfig prefers in-cluster config because these services normally run
// inside Kubernetes, but it falls back to the local kubeconfig so the same
// binaries can be exercised directly during development.
func KubeConfig() (*rest.Config, error) {
	if cfg, err := ctrl.GetConfig(); err == nil {
		return cfg, nil
	}
	return clientcmd.BuildConfigFromFlags("", clientcmd.RecommendedHomeFile)
}

func EnvOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
