package controller

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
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
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

type AgentCatalogEntryReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

func (r *AgentCatalogEntryReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var agent edgev1.AgentDeployment
	if err := r.Get(ctx, req.NamespacedName, &agent); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	tools, err := r.boundTools(ctx, &agent)
	if err != nil {
		return ctrl.Result{}, err
	}
	calledBy, exposition, err := r.catalogTopology(ctx, &agent)
	if err != nil {
		return ctrl.Result{}, err
	}
	evalScore, err := r.latestEvalScore(ctx, &agent)
	if err != nil {
		return ctrl.Result{}, err
	}

	var entry edgev1.AgentCatalogEntry
	entry.Name = agent.Name
	entry.Namespace = agent.Namespace
	_, err = controllerutil.CreateOrUpdate(ctx, r.Client, &entry, func() error {
		entry.Labels = copyStringMap(agent.Labels)
		if entry.Labels == nil {
			entry.Labels = map[string]string{}
		}
		entry.Labels["edgecore.io/catalog-entry"] = agent.Name
		entry.Spec = edgev1.AgentCatalogEntrySpec{
			AgentDeploymentRef: corev1.LocalObjectReference{Name: agent.Name},
			DisplayName:        catalogDisplayName(agent.Name),
			Description:        fmt.Sprintf("Auto-generated catalog entry for %s", agent.Name),
			Framework:          defaultFramework(agent.Spec.Framework),
			Version:            imageVersion(agent.Spec.Image),
			Capabilities:       catalogCapabilities(&agent),
			Tools:              tools,
			EvalScore:          evalScore,
			CalledBy:           calledBy,
			Exposition:         exposition,
			Documentation:      fmt.Sprintf("https://edgecore.local/agents/%s", agent.Name),
		}
		return controllerutil.SetControllerReference(&agent, &entry, r.Scheme)
	})
	if err != nil {
		return ctrl.Result{}, err
	}

	if err := r.markCatalogEntry(ctx, types.NamespacedName{Name: entry.Name, Namespace: entry.Namespace}, &agent, evalScore); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func (r *AgentCatalogEntryReconciler) catalogTopology(ctx context.Context, agent *edgev1.AgentDeployment) ([]edgev1.AgentCatalogDependency, edgev1.AgentCatalogExposition, error) {
	var bindings edgev1.AgentBindingList
	if err := r.List(ctx, &bindings, client.InNamespace(agent.Namespace)); err != nil {
		return nil, edgev1.AgentCatalogExposition{}, err
	}
	calledBy := make([]edgev1.AgentCatalogDependency, 0)
	for _, binding := range bindings.Items {
		if binding.Spec.Target.AgentRef.Name != agent.Name {
			continue
		}
		namespace := binding.Spec.Source.AgentRef.Namespace
		if namespace == "" {
			namespace = binding.Namespace
		}
		calledBy = append(calledBy, edgev1.AgentCatalogDependency{
			Name:      binding.Spec.Source.AgentRef.Name,
			Namespace: namespace,
			SkillID:   binding.Spec.Target.SkillID,
			Purpose:   binding.Spec.Purpose,
		})
	}
	slices.SortFunc(calledBy, func(a, b edgev1.AgentCatalogDependency) int {
		if a.Name == b.Name {
			return strings.Compare(a.SkillID, b.SkillID)
		}
		return strings.Compare(a.Name, b.Name)
	})

	var expositions edgev1.AgentExpositionBindingList
	if err := r.List(ctx, &expositions, client.InNamespace(agent.Namespace)); err != nil {
		return nil, edgev1.AgentCatalogExposition{}, err
	}
	exposition := edgev1.AgentCatalogExposition{}
	for _, binding := range expositions.Items {
		if binding.Spec.AgentRef.Name != agent.Name {
			continue
		}
		if exposition.ModelAlias == "" && strings.TrimSpace(binding.Spec.ModelAlias) != "" {
			exposition.ModelAlias = binding.Spec.ModelAlias
		}
		exposition.BindingRefs = append(exposition.BindingRefs, corev1.ObjectReference{
			Namespace: binding.Namespace,
			Name:      binding.Name,
		})
	}
	if exposition.ModelAlias == "" {
		exposition.ModelAlias = agent.Name
	}
	slices.SortFunc(exposition.BindingRefs, func(a, b corev1.ObjectReference) int {
		return strings.Compare(a.Name, b.Name)
	})
	return calledBy, exposition, nil
}

func (r *AgentCatalogEntryReconciler) boundTools(ctx context.Context, agent *edgev1.AgentDeployment) ([]string, error) {
	var bindings edgev1.CLIToolBindingList
	if err := r.List(ctx, &bindings, client.InNamespace(agent.Namespace)); err != nil {
		return nil, err
	}
	tools := make([]string, 0)
	for _, binding := range bindings.Items {
		if binding.Spec.AgentDeploymentRef.Name != agent.Name {
			continue
		}
		for _, tool := range binding.Spec.ToolRefs {
			if !slices.Contains(tools, tool.ToolName) {
				tools = append(tools, tool.ToolName)
			}
		}
	}
	slices.Sort(tools)
	return tools, nil
}

func (r *AgentCatalogEntryReconciler) latestEvalScore(ctx context.Context, agent *edgev1.AgentDeployment) (edgev1.AgentCatalogEvalScore, error) {
	var evals edgev1.AgentEvalJobList
	if err := r.List(ctx, &evals, client.InNamespace(agent.Namespace)); err != nil {
		return edgev1.AgentCatalogEvalScore{}, err
	}
	var latest *edgev1.AgentEvalJob
	for i := range evals.Items {
		item := &evals.Items[i]
		if item.Spec.AgentDeploymentRef.Name != agent.Name {
			continue
		}
		if latest == nil || item.CreationTimestamp.After(latest.CreationTimestamp.Time) {
			latest = item
		}
	}
	if latest == nil {
		return edgev1.AgentCatalogEvalScore{}, nil
	}
	lastEvalAt := latest.CreationTimestamp.Time.UTC().Format(time.RFC3339)
	return edgev1.AgentCatalogEvalScore{
		Latest:     latest.Status.Score,
		Threshold:  latest.Spec.PassThreshold,
		LastEvalAt: lastEvalAt,
	}, nil
}

func (r *AgentCatalogEntryReconciler) markCatalogEntry(ctx context.Context, name types.NamespacedName, agent *edgev1.AgentDeployment, evalScore edgev1.AgentCatalogEvalScore) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var latest edgev1.AgentCatalogEntry
		if err := r.Get(ctx, name, &latest); err != nil {
			if apierrors.IsNotFound(err) {
				return nil
			}
			return err
		}
		phase := string(agent.Status.Phase)
		health := deriveCatalogHealth(agent, evalScore)
		if latest.Status.Phase == phase && latest.Status.Health == health {
			return nil
		}
		latest.Status.Phase = phase
		latest.Status.Health = health
		latest.Status.Conditions = upsertCondition(latest.Status.Conditions, metav1.Condition{
			Type:               "Cataloged",
			Status:             metav1.ConditionTrue,
			Reason:             "Reconciled",
			Message:            "catalog entry matches current agent state",
			LastTransitionTime: metav1.NewTime(time.Now().UTC()),
		})
		return r.Status().Update(ctx, &latest)
	})
}

func (r *AgentCatalogEntryReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		Named("agentcatalogentry").
		For(&edgev1.AgentDeployment{}).
		Owns(&edgev1.AgentCatalogEntry{}).
		Watches(&edgev1.AgentEvalJob{}, handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, obj client.Object) []reconcile.Request {
			job, ok := obj.(*edgev1.AgentEvalJob)
			if !ok {
				return nil
			}
			return []reconcile.Request{{NamespacedName: types.NamespacedName{
				Namespace: job.Namespace,
				Name:      job.Spec.AgentDeploymentRef.Name,
			}}}
		})).
		Watches(&edgev1.CLIToolBinding{}, handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, obj client.Object) []reconcile.Request {
			binding, ok := obj.(*edgev1.CLIToolBinding)
			if !ok {
				return nil
			}
			return []reconcile.Request{{NamespacedName: types.NamespacedName{
				Namespace: binding.Namespace,
				Name:      binding.Spec.AgentDeploymentRef.Name,
			}}}
		})).
		Watches(&edgev1.AgentBinding{}, handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, obj client.Object) []reconcile.Request {
			binding, ok := obj.(*edgev1.AgentBinding)
			if !ok {
				return nil
			}
			return []reconcile.Request{{NamespacedName: types.NamespacedName{
				Namespace: binding.Namespace,
				Name:      binding.Spec.Target.AgentRef.Name,
			}}}
		})).
		Watches(&edgev1.AgentExpositionBinding{}, handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, obj client.Object) []reconcile.Request {
			binding, ok := obj.(*edgev1.AgentExpositionBinding)
			if !ok {
				return nil
			}
			namespace := binding.Spec.AgentRef.Namespace
			if namespace == "" {
				namespace = binding.Namespace
			}
			return []reconcile.Request{{NamespacedName: types.NamespacedName{
				Namespace: namespace,
				Name:      binding.Spec.AgentRef.Name,
			}}}
		})).
		Complete(r)
}

func catalogCapabilities(agent *edgev1.AgentDeployment) []string {
	capabilities := []string{"http"}
	if agent.Spec.HITL != nil && agent.Spec.HITL.Enabled {
		capabilities = append(capabilities, "hitl")
	}
	if agent.Spec.Artifacts != nil && agent.Spec.Artifacts.Enabled {
		capabilities = append(capabilities, "artifacts")
	}
	if workspaceEnabled(agent.Spec.Workspace) {
		capabilities = append(capabilities, "workspace")
	}
	slices.Sort(capabilities)
	return capabilities
}

func catalogDisplayName(name string) string {
	parts := strings.Split(strings.ReplaceAll(name, "-", " "), " ")
	for i, part := range parts {
		if part == "" {
			continue
		}
		parts[i] = strings.ToUpper(part[:1]) + part[1:]
	}
	return strings.Join(parts, " ")
}

func imageVersion(image string) string {
	if idx := strings.LastIndex(image, ":"); idx >= 0 && idx < len(image)-1 {
		return image[idx+1:]
	}
	return "latest"
}

func deriveCatalogHealth(agent *edgev1.AgentDeployment, evalScore edgev1.AgentCatalogEvalScore) string {
	if agent.Status.Phase == edgev1.AgentPhaseFailed {
		return "critical"
	}
	if strings.TrimSpace(evalScore.Latest) == "" {
		if agent.Status.ReadyReplicas > 0 {
			return "healthy"
		}
		return "degraded"
	}
	score, err := strconv.ParseFloat(evalScore.Latest, 64)
	if err != nil {
		return "degraded"
	}
	if score >= 0.9 && agent.Status.ReadyReplicas > 0 {
		return "healthy"
	}
	if score >= 0.5 {
		return "degraded"
	}
	return "critical"
}
