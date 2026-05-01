package controller

import (
	"context"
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

const defaultWorkspaceStorageClass = ""

type AgentWorkspaceReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

func (r *AgentWorkspaceReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var workspace edgev1.AgentWorkspace
	if err := r.Get(ctx, req.NamespacedName, &workspace); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	if err := r.reconcilePVC(ctx, &workspace); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.markWorkspaceReady(ctx, client.ObjectKeyFromObject(&workspace)); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func (r *AgentWorkspaceReconciler) reconcilePVC(ctx context.Context, workspace *edgev1.AgentWorkspace) error {
	var pvc corev1.PersistentVolumeClaim
	pvc.Name = workspacePVCName(workspace.Name)
	pvc.Namespace = workspace.Namespace
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, &pvc, func() error {
		pvc.Labels = agentLabels(workspace.Spec.AgentDeploymentRef.Name, "custom")
		pvc.Spec.AccessModes = []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}
		pvc.Spec.Resources = corev1.VolumeResourceRequirements{
			Requests: corev1.ResourceList{
				corev1.ResourceStorage: workspaceStorageSize(workspace.Spec.StorageSize),
			},
		}
		if storageClassName(workspace.Spec.StorageClassName) != nil {
			pvc.Spec.StorageClassName = storageClassName(workspace.Spec.StorageClassName)
		}
		pvc.Spec.VolumeMode = ptrPersistentVolumeMode(corev1.PersistentVolumeFilesystem)
		return controllerutil.SetControllerReference(workspace, &pvc, r.Scheme)
	})
	return err
}

func (r *AgentWorkspaceReconciler) markWorkspaceReady(ctx context.Context, name types.NamespacedName) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var latest edgev1.AgentWorkspace
		if err := r.Get(ctx, name, &latest); err != nil {
			return err
		}
		observedPVC := workspacePVCName(latest.Name)
		if latest.Status.Phase == "Ready" && latest.Status.ObservedPVC == observedPVC {
			return nil
		}
		latest.Status.Phase = "Ready"
		latest.Status.ObservedPVC = observedPVC
		latest.Status.MountedAgents = []string{latest.Spec.AgentDeploymentRef.Name}
		latest.Status.Conditions = upsertCondition(latest.Status.Conditions, metav1.Condition{
			Type:               "PersistentVolumeClaimReady",
			Status:             metav1.ConditionTrue,
			Reason:             "Reconciled",
			Message:            "workspace PVC is available for mounting",
			LastTransitionTime: metav1.NewTime(time.Now().UTC()),
		})
		return r.Status().Update(ctx, &latest)
	})
}

func (r *AgentWorkspaceReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&edgev1.AgentWorkspace{}).
		Owns(&corev1.PersistentVolumeClaim{}).
		Complete(r)
}

func buildAgentWorkspace(agent *edgev1.AgentDeployment) *edgev1.AgentWorkspace {
	return &edgev1.AgentWorkspace{
		ObjectMeta: metav1.ObjectMeta{
			Name:      agent.Name,
			Namespace: agent.Namespace,
			Labels:    agentLabels(agent.Name, defaultFramework(agent.Spec.Framework)),
		},
		Spec: edgev1.AgentWorkspaceSpec{
			AgentDeploymentRef: corev1.LocalObjectReference{Name: agent.Name},
			StorageSize:        workspaceStorageSize(agent.Spec.Workspace.StorageSize),
			StorageClassName:   agent.Spec.Workspace.StorageClassName,
			RetentionPolicy:    workspaceRetentionPolicy(agent.Spec.Workspace.RetentionPolicy),
			ReadOnly:           agent.Spec.Workspace.ReadOnly,
		},
	}
}

func workspacePVCName(agentName string) string {
	return agentName + "-workspace"
}

func workspaceStorageSize(requested resource.Quantity) resource.Quantity {
	if requested.IsZero() {
		return resource.MustParse("1Gi")
	}
	return requested
}

func workspaceRetentionPolicy(policy string) string {
	if policy == "" {
		return "retain"
	}
	return policy
}

func storageClassName(name string) *string {
	if name == "" {
		if defaultWorkspaceStorageClass == "" {
			return nil
		}
		fallback := defaultWorkspaceStorageClass
		return &fallback
	}
	return &name
}

func ptrPersistentVolumeMode(mode corev1.PersistentVolumeMode) *corev1.PersistentVolumeMode {
	return &mode
}
