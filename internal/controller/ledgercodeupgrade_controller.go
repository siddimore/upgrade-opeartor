/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"errors"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	ctrllog "sigs.k8s.io/controller-runtime/pkg/log"

	appsv1alpha1 "github.com/siddimore/codeupgrade-operator/api/v1alpha1"
)

// LedgerCodeUpgradeReconciler reconciles a LedgerCodeUpgrade object
type LedgerCodeUpgradeReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	Queue  UpgradeQueue
}

// +kubebuilder:rbac:groups=apps.ledger.com,resources=ledgercodeupgrades,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=apps.ledger.com,resources=ledgercodeupgrades/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=apps.ledger.com,resources=ledgercodeupgrades/finalizers,verbs=update

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// TODO(user): Modify the Reconcile function to compare the state specified by
// the LedgerCodeUpgrade object against the actual cluster state, and then
// perform operations to make the cluster state reflect the state specified by
// the user.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.24.1/pkg/reconcile
// func (r *LedgerCodeUpgradeReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
// 	_ = logf.FromContext(ctx)

// 	// TODO(user): your logic here

// 	return ctrl.Result{}, nil
// }

type UpgradeQueue interface {
	SendUpgrade(
		ctx context.Context,
		msg UpgradeMessage,
	) error
}

type UpgradeMessage struct {
	RequestID      string `json:"requestId"`
	Namespace      string `json:"namespace"`
	LedgerName     string `json:"ledgerName"`
	ResourceUID    string `json:"resourceUid"`
	CurrentVersion string `json:"currentVersion"`
	TargetVersion  string `json:"targetVersion"`
}

const (
	phaseQueued     = "Queued"
	phaseInProgress = "InProgress"
	phaseCompleted  = "Completed"
	phaseFailed     = "Failed"
)

var errUpgradeQueueNotConfigured = errors.New("upgrade queue is not configured")

func (r *LedgerCodeUpgradeReconciler) Reconcile(
	ctx context.Context,
	req ctrl.Request,
) (ctrl.Result, error) {

	logger := ctrllog.FromContext(ctx)

	// ---------------------------------------------------------
	// 1. Read the LedgerCodeUpgrade object
	// ---------------------------------------------------------

	var upgrade appsv1alpha1.LedgerCodeUpgrade

	if err := r.Get(ctx, req.NamespacedName, &upgrade); err != nil {

		// Object was deleted.
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}

		return ctrl.Result{}, err
	}

	logger.Info(
		"reconciling ledger code upgrade",
		"name", upgrade.Name,
		"currentVersion", upgrade.Spec.CurrentVersion,
		"targetVersion", upgrade.Spec.TargetVersion,
		"phase", upgrade.Status.Phase,
	)

	// ---------------------------------------------------------
	// 2. If we've already processed this generation, look at
	//    the operation state rather than enqueueing again.
	// ---------------------------------------------------------

	if upgrade.Status.ObservedGeneration == upgrade.Generation {
		switch upgrade.Status.Phase {
		case phaseQueued:
			logger.Info(
				"Upgrade already queued",
				"requestID", upgrade.Status.RequestID,
			)

			return ctrl.Result{
				RequeueAfter: 10 * time.Second,
			}, nil

		case phaseInProgress:
			logger.Info(
				"Upgrade currently running",
				"requestID", upgrade.Status.RequestID,
			)

			return ctrl.Result{
				RequeueAfter: 10 * time.Second,
			}, nil

		case phaseCompleted:
			logger.Info("Upgrade already completed")
			return ctrl.Result{}, nil

		case phaseFailed:
			logger.Info(
				"Upgrade failed",
				"requestID", upgrade.Status.RequestID,
			)
			return ctrl.Result{}, nil
		}
	}

	// ---------------------------------------------------------
	// 3. No operation exists yet.
	//
	// Generate a deterministic request ID.
	// ---------------------------------------------------------

	requestID := createRequestID(
		string(upgrade.UID),
		upgrade.Generation,
	)

	msg := UpgradeMessage{
		RequestID:      requestID,
		Namespace:      upgrade.Namespace,
		LedgerName:     upgrade.Name,
		ResourceUID:    string(upgrade.UID),
		CurrentVersion: upgrade.Spec.CurrentVersion,
		TargetVersion:  upgrade.Spec.TargetVersion,
	}

	logger.Info(
		"sending upgrade request",
		"requestID", requestID,
	)

	// ---------------------------------------------------------
	// 4. Put the message onto the queue.
	// ---------------------------------------------------------

	if r.Queue == nil {
		logger.Error(errUpgradeQueueNotConfigured, "Failed to queue upgrade", "requestID", requestID)
		return ctrl.Result{}, errUpgradeQueueNotConfigured
	}

	if err := r.Queue.SendUpgrade(ctx, msg); err != nil {

		logger.Error(
			err,
			"Failed to queue upgrade",
			"requestID", requestID,
		)

		// Return the error.
		//
		// controller-runtime's rate-limited workqueue will retry
		// reconciliation.
		return ctrl.Result{}, err
	}

	// ---------------------------------------------------------
	// 5. Queue operation succeeded.
	//
	// Record this in Status so subsequent reconciliations don't
	// intentionally create another operation.
	// ---------------------------------------------------------

	upgrade.Status.Phase = phaseQueued
	upgrade.Status.RequestID = requestID
	upgrade.Status.ObservedGeneration = upgrade.Generation
	upgrade.Status.Message = "Upgrade request successfully queued"

	if err := r.Status().Update(ctx, &upgrade); err != nil {
		return ctrl.Result{}, err
	}

	logger.Info(
		"Upgrade successfully queued",
		"requestID", requestID,
	)

	// ---------------------------------------------------------
	// 6. Come back later to observe the operation.
	// ---------------------------------------------------------

	return ctrl.Result{
		RequeueAfter: 10 * time.Second,
	}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *LedgerCodeUpgradeReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&appsv1alpha1.LedgerCodeUpgrade{}).
		Named("ledgercodeupgrade").
		Complete(r)
}
