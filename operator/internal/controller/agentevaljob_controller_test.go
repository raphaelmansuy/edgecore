package controller

import (
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

func TestEvalTargetURLDefaultsToHealthEndpoint(t *testing.T) {
	eval := &edgev1.AgentEvalJob{
		ObjectMeta: metav1.ObjectMeta{Name: "hello-eval", Namespace: "dev"},
		Spec: edgev1.AgentEvalJobSpec{
			AgentDeploymentRef: corev1.LocalObjectReference{Name: "hello-agent"},
		},
	}

	if got := evalTargetURL(eval); got != "http://hello-agent.dev.svc.cluster.local:8080/health" {
		t.Fatalf("target url = %q, want default health endpoint", got)
	}
}

func TestBuildEvalScriptChecksStatusAndBody(t *testing.T) {
	eval := &edgev1.AgentEvalJob{
		ObjectMeta: metav1.ObjectMeta{Name: "hello-eval", Namespace: "dev"},
		Spec: edgev1.AgentEvalJobSpec{
			AgentDeploymentRef: corev1.LocalObjectReference{Name: "hello-agent"},
			SmokeTest: edgev1.EvalSmokeTest{
				ExpectedBodyContains: `"status":"ok"`,
			},
		},
	}

	script, timeout := buildEvalScript(eval)
	if timeout != 15 {
		t.Fatalf("timeout = %d, want default 15", timeout)
	}
	for _, snippet := range []string{"curl -sS", "EXPECTED_STATUS", "EXPECTED_BODY_CONTAINS", "edgecore-score=1.0"} {
		if !strings.Contains(script, snippet) {
			t.Fatalf("script missing %q", snippet)
		}
	}
}

func TestPassesThreshold(t *testing.T) {
	passed, err := passesThreshold("0.80", "1.0")
	if err != nil {
		t.Fatalf("passesThreshold returned error: %v", err)
	}
	if !passed {
		t.Fatal("expected score 1.0 to pass threshold 0.80")
	}
}
