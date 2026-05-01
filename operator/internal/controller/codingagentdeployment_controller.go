package controller

import (
	"context"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

type CodingAgentDeploymentReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

func (r *CodingAgentDeploymentReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var coding edgev1.CodingAgentDeployment
	if err := r.Get(ctx, req.NamespacedName, &coding); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	var deployment edgev1.AgentDeployment
	deployment.Name = coding.Name
	deployment.Namespace = coding.Namespace
	var err error
	err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
		_, updateErr := controllerutil.CreateOrUpdate(ctx, r.Client, &deployment, func() error {
			desired := buildCodingAgentDeployment(&coding)
			deployment.Labels = desired.Labels
			deployment.Annotations = desired.Annotations
			deployment.Spec = desired.Spec
			return controllerutil.SetControllerReference(&coding, &deployment, r.Scheme)
		})
		return updateErr
	})
	if err != nil {
		return ctrl.Result{}, err
	}

	if err := r.markCodingReady(ctx, client.ObjectKeyFromObject(&coding), deployment.Status.ReadyReplicas); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func buildCodingAgentDeployment(coding *edgev1.CodingAgentDeployment) *edgev1.AgentDeployment {
	storage := resource.MustParse("20Gi")
	image := coding.Spec.Agent.Image
	if image == "" {
		image = defaultCodingImage(coding.Spec.Agent.Type, coding.Spec.Agent.Version)
	}
	agent := &edgev1.AgentDeployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      coding.Name,
			Namespace: coding.Namespace,
			Labels:    agentLabels(coding.Name, "custom"),
			Annotations: map[string]string{
				"edgecore.io/byoa":       "true",
				"edgecore.io/source-crd": "CodingAgentDeployment",
			},
		},
		Spec: edgev1.AgentDeploymentSpec{
			Image:     image,
			Framework: "custom",
			Compute: edgev1.ComputeSpec{
				Runtime: edgev1.RuntimeKataFirecracker,
				CPU:     codingCPU(coding.Spec.Resources),
				Memory:  codingMemory(coding.Spec.Resources),
			},
			Artifacts: &edgev1.ArtifactsSpec{
				Enabled: coding.Spec.Artifacts != nil,
			},
			Workspace: &edgev1.WorkspaceSpec{
				Enabled:          true,
				StorageSize:      storage,
				StorageClassName: "",
				RetentionPolicy:  "retain",
			},
			Env: append([]corev1.EnvVar{
				{Name: "CODING_AGENT_TYPE", Value: coding.Spec.Agent.Type},
				{Name: "CODING_AGENT_BINARY", Value: coding.Spec.Agent.Binary},
				{Name: "CODING_AGENT_ENTRYPOINT", Value: strings.Join(coding.Spec.Agent.Entrypoint, " ")},
				{Name: "EDGECORE_ALLOWED_COMMANDS", Value: strings.Join(shellAllowed(coding.Spec.ShellPolicy), ",")},
				{Name: "EDGECORE_DENIED_PATTERNS", Value: strings.Join(shellDenied(coding.Spec.ShellPolicy), ",")},
				{Name: "EDGECORE_INSTRUCTION_PATH", Value: instructionPath(coding.Spec.InstructionFile)},
				{Name: "EDGECORE_WORKSPACE_TEMPLATE", Value: coding.Spec.Workspace.Ref},
			}, coding.Spec.Env...),
		},
	}
	return agent
}

func defaultCodingImage(agentType, version string) string {
	if version == "" {
		version = "latest"
	}
	if agentType == "" {
		agentType = "custom"
	}
	return "edgecore/" + agentType + ":" + version
}

func codingCPU(resources corev1.ResourceRequirements) resource.Quantity {
	if cpu, ok := resources.Requests[corev1.ResourceCPU]; ok && !cpu.IsZero() {
		return cpu
	}
	return resource.MustParse("2")
}

func codingMemory(resources corev1.ResourceRequirements) resource.Quantity {
	if memory, ok := resources.Requests[corev1.ResourceMemory]; ok && !memory.IsZero() {
		return memory
	}
	return resource.MustParse("4Gi")
}

func shellAllowed(spec *edgev1.CodingShellPolicySpec) []string {
	if spec == nil {
		return nil
	}
	return spec.AllowedCommands
}

func shellDenied(spec *edgev1.CodingShellPolicySpec) []string {
	if spec == nil {
		return nil
	}
	return spec.DeniedPatterns
}

func instructionPath(spec *edgev1.CodingInstructionFileSpec) string {
	if spec == nil {
		return ""
	}
	return spec.MountPath
}

func (r *CodingAgentDeploymentReconciler) markCodingReady(ctx context.Context, name types.NamespacedName, readyReplicas int32) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var latest edgev1.CodingAgentDeployment
		if err := r.Get(ctx, name, &latest); err != nil {
			return err
		}
		if latest.Status.Phase == edgev1.CodingAgentDeploymentPhaseReady &&
			latest.Status.ObservedAgentDeployment == latest.Name &&
			latest.Status.ReadyReplicas == readyReplicas {
			return nil
		}
		latest.Status.Phase = edgev1.CodingAgentDeploymentPhaseReady
		latest.Status.ObservedAgentDeployment = latest.Name
		latest.Status.ReadyReplicas = readyReplicas
		latest.Status.Conditions = upsertCondition(latest.Status.Conditions, metav1.Condition{
			Type:               "Ready",
			Status:             metav1.ConditionTrue,
			Reason:             "Reconciled",
			Message:            "coding agent deployment projected onto AgentDeployment and status synchronized",
			LastTransitionTime: metav1.NewTime(time.Now().UTC()),
		})
		return r.Status().Update(ctx, &latest)
	})
}

func (r *CodingAgentDeploymentReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&edgev1.CodingAgentDeployment{}).
		Owns(&edgev1.AgentDeployment{}).
		Complete(r)
}
