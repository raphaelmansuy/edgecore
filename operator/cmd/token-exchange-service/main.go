package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/edgecore-io/edgecore/internal/platform"
	"github.com/edgecore-io/edgecore/internal/tes"
)

func main() {
	var addr string
	var namespace string
	var signingKey string

	flag.StringVar(&addr, "listen-address", ":8080", "HTTP listen address")
	flag.StringVar(&namespace, "default-namespace", platform.EnvOr("EDGECORE_TES_DEFAULT_NAMESPACE", "edgecore-system"), "default namespace for delegated credential records")
	flag.StringVar(&signingKey, "signing-key", platform.EnvOr("EDGECORE_TES_SIGNING_KEY", "edgecore-dev-signing-key"), "HMAC signing key for local delegated token minting")
	flag.Parse()

	cfg, err := platform.KubeConfig()
	if err != nil {
		log.Fatal(err)
	}
	k8sClient, err := client.New(cfg, client.Options{Scheme: tes.NewScheme()})
	if err != nil {
		log.Fatal(err)
	}

	server := &tes.Server{
		Client:           k8sClient,
		SigningKey:       []byte(signingKey),
		DefaultNamespace: namespace,
		TokenTTL:         15 * time.Minute,
	}

	log.Printf("edgecore token-exchange-service listening on %s", addr)
	if err := http.ListenAndServe(addr, server.Handler()); err != nil {
		log.Fatal(err)
	}
}
