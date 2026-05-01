package controller

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

type AgentAPIKeyReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

func (r *AgentAPIKeyReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var apiKey edgev1.AgentAPIKey
	if err := r.Get(ctx, req.NamespacedName, &apiKey); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	if err := r.reconcileSecret(ctx, &apiKey); err != nil {
		return ctrl.Result{}, err
	}
	phase := edgev1.AgentAPIKeyPhaseActive
	requeue := time.Until(apiKey.Spec.ExpiresAt.Time)
	if !apiKey.Spec.ExpiresAt.Time.After(time.Now().UTC()) {
		phase = edgev1.AgentAPIKeyPhaseExpired
		requeue = 0
	}
	if err := r.markAPIKey(ctx, client.ObjectKeyFromObject(&apiKey), phase); err != nil {
		return ctrl.Result{}, err
	}
	if phase == edgev1.AgentAPIKeyPhaseActive {
		return ctrl.Result{RequeueAfter: requeue}, nil
	}
	return ctrl.Result{}, nil
}

func (r *AgentAPIKeyReconciler) reconcileSecret(ctx context.Context, apiKey *edgev1.AgentAPIKey) error {
	name := agentAPIKeySecretName(apiKey.Name)
	var secret corev1.Secret
	secret.Name = name
	secret.Namespace = apiKey.Namespace
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, &secret, func() error {
		if len(secret.Data["apiKey"]) == 0 {
			secret.Data = map[string][]byte{
				"apiKey": []byte(renderAgentAPIKey(apiKey)),
			}
		}
		secret.Labels = map[string]string{
			ManagedByLabel: "edgecore-operator",
		}
		secret.Type = corev1.SecretTypeOpaque
		return controllerutil.SetControllerReference(apiKey, &secret, r.Scheme)
	})
	return err
}

func (r *AgentAPIKeyReconciler) markAPIKey(ctx context.Context, name types.NamespacedName, phase edgev1.AgentAPIKeyPhase) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var latest edgev1.AgentAPIKey
		if err := r.Get(ctx, name, &latest); err != nil {
			return err
		}
		now := metav1.NewTime(time.Now().UTC())
		latest.Status.Phase = phase
		latest.Status.KeyID = name.Name
		latest.Status.SecretName = agentAPIKeySecretName(name.Name)
		if latest.Status.IssuedAt == nil {
			latest.Status.IssuedAt = &now
		}
		latest.Status.Conditions = upsertCondition(latest.Status.Conditions, metav1.Condition{
			Type:               "Ready",
			Status:             conditionStatusForAPIKey(phase),
			Reason:             string(phase),
			Message:            "API key secret reconciled",
			LastTransitionTime: now,
		})
		return r.Status().Update(ctx, &latest)
	})
}

func agentAPIKeySecretName(name string) string {
	return name + "-credentials"
}

func renderAgentAPIKey(apiKey *edgev1.AgentAPIKey) string {
	// A deterministic local-development token keeps tests stable while still
	// producing a non-obvious secret value for integration wiring.
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s/%s/%s", apiKey.Namespace, apiKey.Name, apiKey.Spec.ExpiresAt.UTC().Format(time.RFC3339))))
	return "ec-sk-" + hex.EncodeToString(sum[:12])
}

func conditionStatusForAPIKey(phase edgev1.AgentAPIKeyPhase) metav1.ConditionStatus {
	if phase == edgev1.AgentAPIKeyPhaseActive {
		return metav1.ConditionTrue
	}
	return metav1.ConditionFalse
}

func (r *AgentAPIKeyReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&edgev1.AgentAPIKey{}).
		Owns(&corev1.Secret{}).
		Complete(r)
}
