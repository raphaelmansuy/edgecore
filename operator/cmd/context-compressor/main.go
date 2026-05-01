package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/edgecore-io/edgecore/internal/compression"
	"github.com/edgecore-io/edgecore/internal/platform"
)

func main() {
	var addr string
	var gatewayURL string
	var defaultNamespace string
	var summaryModel string
	var preserveLastNTurns int

	flag.StringVar(&addr, "listen-address", ":8080", "HTTP listen address")
	flag.StringVar(&gatewayURL, "gateway-url", platform.EnvOr("EDGECORE_GATEWAY_URL", "http://litellm-proxy.edgecore-system.svc.cluster.local:4000"), "OpenAI-compatible gateway base URL")
	flag.StringVar(&defaultNamespace, "default-namespace", platform.EnvOr("EDGECORE_COMPRESSOR_DEFAULT_NAMESPACE", "edgecore-system"), "fallback tenant namespace when callers omit one")
	flag.StringVar(&summaryModel, "summary-model", platform.EnvOr("EDGECORE_COMPRESSOR_SUMMARY_MODEL", "local-llama"), "model name used for compression summaries")
	flag.IntVar(&preserveLastNTurns, "preserve-last-n-turns", 5, "number of recent turns to preserve verbatim")
	flag.Parse()

	server := &compression.Server{
		Summarizer: &compression.GatewaySummarizer{
			BaseURL: gatewayURL,
			HTTPClient: &http.Client{
				Timeout: 15 * time.Second,
			},
		},
		DefaultNamespace:   defaultNamespace,
		DefaultModel:       summaryModel,
		Threshold:          0.8,
		PreserveLastNTurns: preserveLastNTurns,
	}

	log.Printf("edgecore context-compressor listening on %s", addr)
	if err := http.ListenAndServe(addr, server.Handler()); err != nil {
		log.Fatal(err)
	}
}
