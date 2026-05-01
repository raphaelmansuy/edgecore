package webhook

import (
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

func TestValidatorRejectsRuncOutsideDev(t *testing.T) {
	agent := validAgent("prod")
	agent.Spec.Compute.Runtime = edgev1.RuntimeRunc

	err := AgentDeploymentValidator{}.Validate(agent)
	if err == nil || !strings.Contains(err.Error(), "dev namespace") {
		t.Fatalf("expected runc namespace validation error, got %v", err)
	}
}

func TestValidatorAllowsRuncInDev(t *testing.T) {
	agent := validAgent("dev")
	agent.Spec.Compute.Runtime = edgev1.RuntimeRunc

	validator := AgentDeploymentValidator{}
	if err := validator.Validate(agent); err != nil {
		t.Fatalf("expected dev runc exception to pass, got %v", err)
	}
}

func TestValidatorRequiresResourcesAndScalingOrder(t *testing.T) {
	agent := validAgent("agents")
	agent.Spec.Compute.CPU = resource.Quantity{}
	agent.Spec.Scaling = edgev1.ScalingSpec{MinReplicas: 3, MaxReplicas: 2}

	err := AgentDeploymentValidator{}.Validate(agent)
	if err == nil {
		t.Fatal("expected validation error")
	}
	if !strings.Contains(err.Error(), "cpu") || !strings.Contains(err.Error(), "maxReplicas") {
		t.Fatalf("expected resource and scaling errors, got %v", err)
	}
}

func validAgent(namespace string) *edgev1.AgentDeployment {
	return &edgev1.AgentDeployment{
		ObjectMeta: metav1.ObjectMeta{Name: "hello-agent", Namespace: namespace},
		Spec: edgev1.AgentDeploymentSpec{
			Image: "ghcr.io/edgecore/hello-agent:v1",
			Compute: edgev1.ComputeSpec{
				Runtime: edgev1.RuntimeKataFirecracker,
				CPU:     resource.MustParse("500m"),
				Memory:  resource.MustParse("512Mi"),
			},
			Scaling: edgev1.ScalingSpec{MinReplicas: 0, MaxReplicas: 10},
		},
	}
}
