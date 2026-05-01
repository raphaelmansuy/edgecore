package webhook

import (
	"fmt"

	"k8s.io/apimachinery/pkg/util/validation/field"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

type AgentDeploymentValidator struct{}

func (AgentDeploymentValidator) Validate(agent *edgev1.AgentDeployment) error {
	var errs field.ErrorList
	root := field.NewPath("spec")

	if agent.Spec.Image == "" {
		errs = append(errs, field.Required(root.Child("image"), "agent image is required"))
	}

	runtime := agent.Spec.Compute.Runtime
	if runtime == "" {
		runtime = edgev1.RuntimeKataFirecracker
	}
	switch runtime {
	case edgev1.RuntimeKataFirecracker, edgev1.RuntimeGVisor, edgev1.RuntimeRunc:
	default:
		errs = append(errs, field.NotSupported(root.Child("compute", "runtime"), runtime, []string{"kata-fc", "gvisor", "runc"}))
	}

	// runc is useful for local development, but it collapses the production
	// isolation boundary. Keeping the exception namespace-scoped makes the risk
	// explicit and easy to audit.
	if runtime == edgev1.RuntimeRunc && agent.Namespace != "dev" {
		errs = append(errs, field.Invalid(
			root.Child("compute", "runtime"),
			runtime,
			"runc runtime is only permitted in the dev namespace; use kata-fc or gvisor",
		))
	}

	if agent.Spec.Compute.CPU.IsZero() {
		errs = append(errs, field.Required(root.Child("compute", "cpu"), "cpu request/limit is required"))
	}
	if agent.Spec.Compute.Memory.IsZero() {
		errs = append(errs, field.Required(root.Child("compute", "memory"), "memory request/limit is required"))
	}

	if agent.Spec.Scaling.MaxReplicas != 0 && agent.Spec.Scaling.MaxReplicas < agent.Spec.Scaling.MinReplicas {
		errs = append(errs, field.Invalid(
			root.Child("scaling", "maxReplicas"),
			agent.Spec.Scaling.MaxReplicas,
			fmt.Sprintf("must be >= minReplicas (%d)", agent.Spec.Scaling.MinReplicas),
		))
	}

	return errs.ToAggregate()
}
