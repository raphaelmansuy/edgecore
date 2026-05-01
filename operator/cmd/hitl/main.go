package main

import (
	"flag"
	"log"
	"net/http"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/edgecore-io/edgecore/internal/hitl"
	"github.com/edgecore-io/edgecore/internal/platform"
)

func main() {
	var addr string
	var namespace string

	flag.StringVar(&addr, "listen-address", ":8080", "HTTP listen address")
	flag.StringVar(&namespace, "default-namespace", platform.EnvOr("EDGECORE_HITL_DEFAULT_NAMESPACE", "edgecore-system"), "default namespace for approvals when the request omits one")
	flag.Parse()

	cfg, err := platform.KubeConfig()
	if err != nil {
		log.Fatal(err)
	}
	k8sClient, err := client.New(cfg, client.Options{Scheme: hitl.NewScheme()})
	if err != nil {
		log.Fatal(err)
	}

	server := &hitl.Server{
		Client:           k8sClient,
		DefaultNamespace: namespace,
	}

	log.Printf("edgecore-hitl listening on %s", addr)
	if err := http.ListenAndServe(addr, server.Handler()); err != nil {
		log.Fatal(err)
	}
}
