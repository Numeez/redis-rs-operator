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

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/Numeez/redis-rs-operator/api/v1alpha1"
)

// RedisRSReconciler reconciles a RedisRS object
type RedisRSReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=cache.numeez.dev,resources=redisrs,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=cache.numeez.dev,resources=redisrs/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=cache.numeez.dev,resources=redisrs/finalizers,verbs=update

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// TODO(user): Modify the Reconcile function to compare the state specified by
// the RedisRS object against the actual cluster state, and then
// perform operations to make the cluster state reflect the state specified by
// the user.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.25.0/pkg/reconcile
func (r *RedisRSReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	var rr v1alpha1.RedisRS
	if err := r.Get(ctx, req.NamespacedName, &rr); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	if err := r.ensureService(ctx, &rr, headlessService(&rr)); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.ensureService(ctx, &rr, service(&rr)); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.ensureStatefulSet(ctx, &rr); err != nil {
		return ctrl.Result{}, err
	}

	log.Info("reconciled", "redisrs", req.NamespacedName)
	return ctrl.Result{}, nil
}

func (r *RedisRSReconciler) ensureService(ctx context.Context, rr *v1alpha1.RedisRS, desired *corev1.Service) error {
	svc := &corev1.Service{ObjectMeta: v1.ObjectMeta{Name: desired.Name, Namespace: desired.Namespace}}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, svc, func() error {
		if svc.CreationTimestamp.IsZero() {
			svc.Spec.ClusterIP = desired.Spec.ClusterIP
		}
		svc.Labels = desired.Labels
		svc.Spec.Selector = desired.Spec.Selector
		svc.Spec.Ports = desired.Spec.Ports
		return controllerutil.SetControllerReference(rr, svc, r.Scheme)
	})
	return err
}

func (r *RedisRSReconciler) ensureStatefulSet(ctx context.Context, rr *v1alpha1.RedisRS) error {
	desired := statefulSet(rr)
	sts := &appsv1.StatefulSet{ObjectMeta: v1.ObjectMeta{Name: desired.Name, Namespace: desired.Namespace}}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, sts, func() error {
		sts.Labels = desired.Labels
		if sts.CreationTimestamp.IsZero() {
			sts.Spec = desired.Spec
		} else {
			sts.Spec.Replicas = desired.Spec.Replicas
			sts.Spec.Template = desired.Spec.Template
		}
		return controllerutil.SetControllerReference(rr, sts, r.Scheme)
	})
	return err
}

// SetupWithManager sets up the controller with the Manager.
func (r *RedisRSReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.RedisRS{}).
		Owns(&appsv1.StatefulSet{}).
		Owns(&corev1.Service{}).
		Named("redisrs").
		Complete(r)
}
