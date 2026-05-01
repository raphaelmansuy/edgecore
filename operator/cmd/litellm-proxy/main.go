package main

import (
	"flag"
	"log"
	"net/http"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/edgecore-io/edgecore/internal/gateway"
	"github.com/edgecore-io/edgecore/internal/platform"
)

func main() {
	var addr string
	var catalogNamespace string
	var defaultNamespace string

	flag.StringVar(&addr, "listen-address", ":4000", "HTTP listen address")
	flag.StringVar(&catalogNamespace, "catalog-namespace", platform.EnvOr("EDGECORE_GATEWAY_CATALOG_NAMESPACE", "edgecore-system"), "namespace that stores ModelCatalogEntry objects")
	flag.StringVar(&defaultNamespace, "default-namespace", platform.EnvOr("EDGECORE_GATEWAY_DEFAULT_NAMESPACE", "edgecore-system"), "fallback tenant namespace when callers omit one")
	flag.Parse()

	cfg, err := platform.KubeConfig()
	if err != nil {
		log.Fatal(err)
	}
	k8sClient, err := client.New(cfg, client.Options{Scheme: gateway.NewScheme()})
	if err != nil {
		log.Fatal(err)
	}

	server := &gateway.Server{
		Client:           k8sClient,
		CatalogNamespace: catalogNamespace,
		DefaultNamespace: defaultNamespace,
	}

	log.Printf("edgecore gateway listening on %s", addr)
	if err := http.ListenAndServe(addr, server.Handler()); err != nil {
		log.Fatal(err)
	}
}
