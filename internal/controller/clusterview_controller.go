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
	"reflect"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	viewv1alpha1 "github.com/NasitSony/clusterview-operator/api/v1alpha1"
	aggregate "github.com/NasitSony/clusterview-operator/internal/aggregate"
)

// ClusterViewReconciler reconciles a ClusterView object
type ClusterViewReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=view.aranya.tech,resources=clusterviews,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=view.aranya.tech,resources=clusterviews/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=view.aranya.tech,resources=clusterviews/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=nodes,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// TODO(user): Modify the Reconcile function to compare the state specified by
// the ClusterView object against the actual cluster state, and then
// perform operations to make the cluster state reflect the state specified by
// the user.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.25.0/pkg/reconcile
func (r *ClusterViewReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	var cv viewv1alpha1.ClusterView
	if err := r.Get(ctx, req.NamespacedName, &cv); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	interval := 30 * time.Second
	if cv.Spec.RefreshInterval.Duration > 0 {
		interval = cv.Spec.RefreshInterval.Duration
	}

	// Both Lists read from the informer cache, not the API server.
	var nodes corev1.NodeList
	if err := r.List(ctx, &nodes); err != nil {
		return ctrl.Result{}, err
	}

	var pods corev1.PodList
	if len(cv.Spec.Namespaces) == 0 {
		if err := r.List(ctx, &pods); err != nil {
			return ctrl.Result{}, err
		}
	} else {
		for _, ns := range cv.Spec.Namespaces {
			var in corev1.PodList
			if err := r.List(ctx, &in, client.InNamespace(ns)); err != nil {
				return ctrl.Result{}, err
			}
			pods.Items = append(pods.Items, in.Items...)
		}
	}

	next := aggregate.ClusterState(&nodes, &pods)

	// Skip the write if nothing changed, or watch events and status writes
	// feed each other into a hot loop.
	if statusEqual(cv.Status, next) {
		return ctrl.Result{RequeueAfter: interval}, nil
	}

	next.ObservedAt = metav1.Now()
	next.Conditions = cv.Status.Conditions
	cv.Status = next

	if err := r.Status().Update(ctx, &cv); err != nil {
		// Conflicts included — returning the error requeues with backoff.
		return ctrl.Result{}, err
	}

	log.Info("status updated", "nodes", next.NodeCount, "pods", next.PodCount)
	return ctrl.Result{RequeueAfter: interval}, nil
}

func statusEqual(a, b viewv1alpha1.ClusterViewStatus) bool {
	a.ObservedAt = metav1.Time{}
	b.ObservedAt = metav1.Time{}
	a.Conditions, b.Conditions = nil, nil
	return reflect.DeepEqual(a, b)
}

// SetupWithManager sets up the controller with the Manager.
func (r *ClusterViewReconciler) SetupWithManager(mgr ctrl.Manager) error {
	mapToAll := func(ctx context.Context, _ client.Object) []reconcile.Request {
		var list viewv1alpha1.ClusterViewList
		if err := r.List(ctx, &list); err != nil {
			return nil
		}
		reqs := make([]reconcile.Request, 0, len(list.Items))
		for i := range list.Items {
			reqs = append(reqs, reconcile.Request{
				NamespacedName: client.ObjectKeyFromObject(&list.Items[i]),
			})
		}
		return reqs
	}

	return ctrl.NewControllerManagedBy(mgr).
		For(&viewv1alpha1.ClusterView{}).
		Watches(&corev1.Node{}, handler.EnqueueRequestsFromMapFunc(mapToAll)).
		Watches(&corev1.Pod{}, handler.EnqueueRequestsFromMapFunc(mapToAll)).
		Named("clusterview").
		Complete(r)
}
