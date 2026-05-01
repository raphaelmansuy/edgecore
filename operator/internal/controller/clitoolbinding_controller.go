package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

type CLIToolBindingReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

type resolvedTool struct {
	Registry          string                  `json:"registry"`
	RegistryNamespace string                  `json:"registryNamespace"`
	ToolName          string                  `json:"toolName"`
	AllowWrite        bool                    `json:"allowWrite"`
	Runtime           edgev1.CLIToolRuntime   `json:"runtime"`
	Image             string                  `json:"image,omitempty"`
	Command           []string                `json:"command,omitempty"`
	OpenAPISpec       *edgev1.OpenAPIToolSpec `json:"openApiSpec,omitempty"`
	Schema            string                  `json:"schema,omitempty"`
}

func (r *CLIToolBindingReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var binding edgev1.CLIToolBinding
	if err := r.Get(ctx, req.NamespacedName, &binding); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	tools, err := r.resolveTools(ctx, &binding)
	if err != nil {
		_ = r.markCLIToolBinding(ctx, req.NamespacedName, "Failed", "", err.Error())
		return ctrl.Result{}, err
	}
	configMapName, err := r.reconcileResolvedConfigMap(ctx, &binding, tools)
	if err != nil {
		_ = r.markCLIToolBinding(ctx, req.NamespacedName, "Failed", "", err.Error())
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, r.markCLIToolBinding(ctx, req.NamespacedName, "Ready", configMapName, "tool binding resolved")
}

func (r *CLIToolBindingReconciler) resolveTools(ctx context.Context, binding *edgev1.CLIToolBinding) ([]resolvedTool, error) {
	resolved := make([]resolvedTool, 0, len(binding.Spec.ToolRefs))
	for _, ref := range binding.Spec.ToolRefs {
		registryNamespace := defaultRegistryNamespace(ref.RegistryNamespace)
		var registry edgev1.CLIToolRegistry
		if err := r.Get(ctx, types.NamespacedName{Name: ref.Registry, Namespace: registryNamespace}, &registry); err != nil {
			return nil, fmt.Errorf("load registry %s/%s: %w", registryNamespace, ref.Registry, err)
		}
		tool, err := findCLITool(registry.Spec.Tools, ref.ToolName)
		if err != nil {
			return nil, fmt.Errorf("resolve tool %s from %s/%s: %w", ref.ToolName, registryNamespace, ref.Registry, err)
		}
		resolved = append(resolved, resolvedTool{
			Registry:          ref.Registry,
			RegistryNamespace: registryNamespace,
			ToolName:          tool.Name,
			AllowWrite:        ref.AllowWrite,
			Runtime:           defaultCLIToolRuntime(tool.Runtime),
			Image:             tool.Image,
			Command:           tool.Command,
			OpenAPISpec:       tool.OpenAPISpec,
			Schema:            tool.Schema,
		})
	}
	return resolved, nil
}

func (r *CLIToolBindingReconciler) reconcileResolvedConfigMap(ctx context.Context, binding *edgev1.CLIToolBinding, tools []resolvedTool) (string, error) {
	payload, err := json.MarshalIndent(map[string]any{
		"agentDeployment": binding.Spec.AgentDeploymentRef.Name,
		"tools":           tools,
	}, "", "  ")
	if err != nil {
		return "", err
	}

	configMapName := binding.Name + "-tools"
	var configMap corev1.ConfigMap
	configMap.Name = configMapName
	configMap.Namespace = binding.Namespace
	_, err = controllerutil.CreateOrUpdate(ctx, r.Client, &configMap, func() error {
		configMap.Labels = map[string]string{
			ManagedByLabel:              "edgecore-operator",
			"edgecore.io/tool-binding":  binding.Name,
			"edgecore.io/agent-target":  binding.Spec.AgentDeploymentRef.Name,
			"app.kubernetes.io/name":    configMapName,
			"app.kubernetes.io/part-of": "edgecore-cli-tools",
		}
		configMap.Data = map[string]string{
			"tools.json": string(payload),
		}
		return controllerutil.SetControllerReference(binding, &configMap, r.Scheme)
	})
	return configMapName, err
}

func (r *CLIToolBindingReconciler) markCLIToolBinding(ctx context.Context, name types.NamespacedName, phase, configMapName, message string) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var latest edgev1.CLIToolBinding
		if err := r.Get(ctx, name, &latest); err != nil {
			return err
		}
		if latest.Status.Phase == phase && latest.Status.ResolvedConfigMap == configMapName {
			return nil
		}
		latest.Status.Phase = phase
		latest.Status.ResolvedConfigMap = configMapName
		latest.Status.Conditions = upsertCondition(latest.Status.Conditions, metav1.Condition{
			Type:               "Ready",
			Status:             conditionStatus(phase == "Ready"),
			Reason:             phase,
			Message:            message,
			LastTransitionTime: metav1.NewTime(time.Now()),
		})
		return r.Status().Update(ctx, &latest)
	})
}

func (r *CLIToolBindingReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&edgev1.CLIToolBinding{}).
		Owns(&corev1.ConfigMap{}).
		Complete(r)
}

func findCLITool(tools []edgev1.CLIToolDefinition, name string) (edgev1.CLIToolDefinition, error) {
	for _, tool := range tools {
		if tool.Name == name {
			return tool, nil
		}
	}
	return edgev1.CLIToolDefinition{}, apierrors.NewNotFound(edgev1.GroupVersion.WithResource("clitools").GroupResource(), name)
}

func defaultRegistryNamespace(namespace string) string {
	if namespace == "" {
		return "edgecore-system"
	}
	return namespace
}

func defaultCLIToolRuntime(runtime edgev1.CLIToolRuntime) edgev1.CLIToolRuntime {
	if runtime == "" {
		return edgev1.CLIToolRuntimeShell
	}
	return runtime
}
