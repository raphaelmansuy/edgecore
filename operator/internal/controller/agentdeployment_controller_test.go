package controller

import (
	"context"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestBuildDeploymentUsesMicroVMRuntimeAndContractEnv(t *testing.T) {
	agent := &edgev1.AgentDeployment{
		ObjectMeta: metav1.ObjectMeta{Name: "hello-agent", Namespace: "agents"},
		Spec: edgev1.AgentDeploymentSpec{
			Image:     "ghcr.io/edgecore/hello-agent:v1",
			Framework: "custom",
			Compute: edgev1.ComputeSpec{
				Runtime: edgev1.RuntimeKataFirecracker,
				CPU:     resource.MustParse("500m"),
				Memory:  resource.MustParse("512Mi"),
			},
		},
	}

	deployment := BuildDeployment(agent)
	pod := deployment.Spec.Template.Spec
	container := pod.Containers[0]

	if pod.RuntimeClassName == nil || *pod.RuntimeClassName != "kata-fc" {
		t.Fatalf("runtimeClassName = %v, want kata-fc", pod.RuntimeClassName)
	}
	assertEnv(t, container.Env, "OTEL_EXPORTER_OTLP_ENDPOINT")
	assertEnv(t, container.Env, "AGENT_DEPLOYMENT_NAME")
	assertEnv(t, container.Env, "CONTEXT_COMPRESSOR_URL")
	assertEnv(t, container.Env, "TOKEN_EXCHANGE_SERVICE_URL")
	if container.ReadinessProbe == nil || container.LivenessProbe == nil {
		t.Fatal("agent contract health probes must be set")
	}
	if container.Resources.Requests.Cpu().String() != "500m" {
		t.Fatalf("cpu request = %s, want 500m", container.Resources.Requests.Cpu().String())
	}
}

func TestBuildDeploymentDefaultsReplicaWhenScalingNotConfigured(t *testing.T) {
	agent := &edgev1.AgentDeployment{
		ObjectMeta: metav1.ObjectMeta{Name: "idle-agent", Namespace: "agents"},
		Spec: edgev1.AgentDeploymentSpec{
			Image: "example.com/agent:v1",
			Compute: edgev1.ComputeSpec{
				CPU:    resource.MustParse("1"),
				Memory: resource.MustParse("1Gi"),
			},
		},
	}

	deployment := BuildDeployment(agent)
	if got := *deployment.Spec.Replicas; got != 1 {
		t.Fatalf("replicas = %d, want 1 when scaling is not configured", got)
	}
}

func TestBuildDeploymentSupportsScaleToZeroWhenHTTPScalingEnabled(t *testing.T) {
	agent := &edgev1.AgentDeployment{
		ObjectMeta: metav1.ObjectMeta{Name: "scale-agent", Namespace: "dev"},
		Spec: edgev1.AgentDeploymentSpec{
			Image: "example.com/agent:v1",
			Compute: edgev1.ComputeSpec{
				CPU:    resource.MustParse("100m"),
				Memory: resource.MustParse("128Mi"),
			},
			Scaling: edgev1.ScalingSpec{MinReplicas: 0, MaxReplicas: 3},
		},
	}

	deployment := BuildDeployment(agent)
	if got := *deployment.Spec.Replicas; got != 0 {
		t.Fatalf("replicas = %d, want 0 when HTTP scale-to-zero is enabled", got)
	}
}

func TestBuildDeploymentOmitsRuntimeClassForDevRunc(t *testing.T) {
	agent := &edgev1.AgentDeployment{
		ObjectMeta: metav1.ObjectMeta{Name: "dev-agent", Namespace: "dev"},
		Spec: edgev1.AgentDeploymentSpec{
			Image: "example.com/agent:v1",
			Compute: edgev1.ComputeSpec{
				Runtime: edgev1.RuntimeRunc,
				CPU:     resource.MustParse("100m"),
				Memory:  resource.MustParse("128Mi"),
			},
		},
	}

	deployment := BuildDeployment(agent)
	if deployment.Spec.Template.Spec.RuntimeClassName != nil {
		t.Fatalf("runtimeClassName = %q, want nil for default OCI runtime", *deployment.Spec.Template.Spec.RuntimeClassName)
	}
	if got := deployment.Spec.Template.Annotations["edgecore.io/runtime-class"]; got != "runc" {
		t.Fatalf("runtime annotation = %q, want runc", got)
	}
}

func TestBuildDeploymentMountsWorkspaceAndIdentityFlags(t *testing.T) {
	agent := &edgev1.AgentDeployment{
		ObjectMeta: metav1.ObjectMeta{Name: "coding-agent", Namespace: "dev"},
		Spec: edgev1.AgentDeploymentSpec{
			Image: "example.com/agent:v1",
			Compute: edgev1.ComputeSpec{
				CPU:    resource.MustParse("250m"),
				Memory: resource.MustParse("512Mi"),
			},
			Identity: &edgev1.AgentIdentitySpec{DPoP: true},
			Workspace: &edgev1.WorkspaceSpec{
				Enabled:     true,
				StorageSize: resource.MustParse("2Gi"),
			},
		},
	}

	deployment := BuildDeployment(agent)
	container := deployment.Spec.Template.Spec.Containers[0]
	assertEnv(t, container.Env, "WORKSPACE_PATH")
	assertEnv(t, container.Env, "AGENT_IDENTITY_DPOP")
	if len(container.VolumeMounts) != 1 || container.VolumeMounts[0].MountPath != "/workspace" {
		t.Fatalf("volume mounts = %#v, want /workspace", container.VolumeMounts)
	}
	if len(deployment.Spec.Template.Spec.Volumes) != 1 {
		t.Fatalf("volumes = %#v, want single workspace volume", deployment.Spec.Template.Spec.Volumes)
	}
	claim := deployment.Spec.Template.Spec.Volumes[0].PersistentVolumeClaim
	if claim == nil || claim.ClaimName != "coding-agent-workspace" {
		t.Fatalf("persistent volume claim = %#v, want coding-agent-workspace", claim)
	}
}

func TestBuildHTTPScaledObjectUsesStableHostAndReplicaBounds(t *testing.T) {
	agent := &edgev1.AgentDeployment{
		ObjectMeta: metav1.ObjectMeta{Name: "hello-agent", Namespace: "dev"},
		Spec: edgev1.AgentDeploymentSpec{
			Framework: "custom",
			Scaling: edgev1.ScalingSpec{
				MinReplicas: 0,
				MaxReplicas: 4,
			},
		},
	}

	resource := buildHTTPScaledObject(agent)
	spec, ok := resource.Object["spec"].(map[string]any)
	if !ok {
		t.Fatal("missing http scaled object spec")
	}
	hosts := spec["hosts"].([]any)
	if got := hosts[0].(string); got != "hello-agent.dev.edgecore.local" {
		t.Fatalf("host = %q, want hello-agent.dev.edgecore.local", got)
	}
	replicas := spec["replicas"].(map[string]any)
	if got := replicas["min"].(int32); got != 0 {
		t.Fatalf("min replicas = %d, want 0", got)
	}
	if got := replicas["max"].(int32); got != 4 {
		t.Fatalf("max replicas = %d, want 4", got)
	}
}

func TestDesiredReplicaPointerPreservesAutoscalerDecision(t *testing.T) {
	currentReplicas := int32(2)
	desiredReplicas := int32(0)
	current := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "hello-agent-scale-zero",
			CreationTimestamp: metav1.Now(),
		},
		Spec: appsv1.DeploymentSpec{Replicas: &currentReplicas},
	}
	desired := &appsv1.Deployment{
		Spec: appsv1.DeploymentSpec{Replicas: &desiredReplicas},
	}

	got := desiredReplicaPointer(current, desired, edgev1.ScalingSpec{MinReplicas: 0, MaxReplicas: 3})
	if got == nil || *got != 2 {
		t.Fatalf("replicas = %v, want current autoscaled value 2", got)
	}
}

func TestDeriveHealthUsesEvalScoreAndReadiness(t *testing.T) {
	scheme := newControllerScheme()
	agent := &edgev1.AgentDeployment{
		ObjectMeta: metav1.ObjectMeta{Name: "hello-agent", Namespace: "dev"},
	}
	eval := &edgev1.AgentEvalJob{
		ObjectMeta: metav1.ObjectMeta{Name: "hello-eval", Namespace: "dev"},
		Spec: edgev1.AgentEvalJobSpec{
			AgentDeploymentRef: corev1.LocalObjectReference{Name: "hello-agent"},
		},
		Status: edgev1.AgentEvalJobStatus{Score: "0.90"},
	}
	k8sClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(agent, eval).
		Build()

	reconciler := &AgentDeploymentReconciler{Client: k8sClient, Scheme: scheme}
	score, reason, err := reconciler.deriveHealth(context.Background(), agent, 1)
	if err != nil {
		t.Fatalf("deriveHealth() error = %v", err)
	}
	if score <= 0.9 {
		t.Fatalf("score = %v, want > 0.9", score)
	}
	if reason == "" {
		t.Fatal("expected non-empty health reason")
	}
}

func assertEnv(t *testing.T, env []corev1.EnvVar, name string) {
	t.Helper()
	for _, item := range env {
		if item.Name == name {
			return
		}
	}
	t.Fatalf("missing env var %s", name)
}
