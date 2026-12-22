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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cachev1alpha1 "github.com/Numeez/redis-rs-operator/api/v1alpha1"
)

var _ = Describe("RedisRS Controller", func() {
	Context("When reconciling a resource", func() {
		const (
			resourceName      = "test-resource"
			resourceNamespace = "default"
		)

		ctx := context.Background()

		typeNamespacedName := types.NamespacedName{
			Name:      resourceName,
			Namespace: resourceNamespace,
		}
		redisrs := &cachev1alpha1.RedisRS{}

		BeforeEach(func() {
			By("creating the custom resource for the Kind RedisRS")
			err := k8sClient.Get(ctx, typeNamespacedName, redisrs)
			if err != nil && errors.IsNotFound(err) {
				resource := &cachev1alpha1.RedisRS{
					ObjectMeta: metav1.ObjectMeta{
						Name:      resourceName,
						Namespace: resourceNamespace,
					},
					// TODO(user): Specify other spec details if needed.
				}
				Expect(k8sClient.Create(ctx, resource)).To(Succeed())
			}
		})

		AfterEach(func() {
			// TODO(user): Cleanup logic after each test, like removing the resource instance.
			resource := &cachev1alpha1.RedisRS{}
			err := k8sClient.Get(ctx, typeNamespacedName, resource)
			Expect(err).NotTo(HaveOccurred())

			By("Cleanup the specific resource instance RedisRS")
			Expect(k8sClient.Delete(ctx, resource)).To(Succeed())
		})
		It("should successfully reconcile the resource", func() {
			By("Reconciling the created resource")
			controllerReconciler := &RedisRSReconciler{
				Client: k8sClient,
				Scheme: k8sClient.Scheme(),
			}

			_, err := controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			Expect(err).NotTo(HaveOccurred())
			// TODO(user): Add more specific assertions depending on your controller's reconciliation logic.
			// Example: If you expect a certain status condition after reconciliation, verify it here.

			By("creating the StatefulSet with the right spec")
			sts := &appsv1.StatefulSet{}
			Expect(k8sClient.Get(ctx, typeNamespacedName, sts)).To(Succeed())
			Expect(sts.Spec.ServiceName).To(Equal(resourceName + "-headless"))
			Expect(*sts.Spec.Replicas).To(Equal(int32(1)))
			Expect(sts.Spec.Template.Spec.Containers[0].Image).To(Equal("redis-rs:slim"))
			storage := sts.Spec.VolumeClaimTemplates[0].Spec.Resources.Requests[corev1.ResourceStorage]
			Expect(storage.String()).To(Equal("1Gi"))

			By("creating the headless Service")
			headless := &corev1.Service{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      resourceName + "-headless",
				Namespace: "default",
			}, headless)).To(Succeed())
			Expect(headless.Spec.ClusterIP).To(Equal(corev1.ClusterIPNone))

			By("creating the normal Service")
			normal := &corev1.Service{}
			Expect(k8sClient.Get(ctx, typeNamespacedName, normal)).To(Succeed())
			Expect(normal.Spec.Ports).To(HaveLen(2))
			Expect(normal.Spec.Ports[0].Name).To(Equal("redis"))
			Expect(normal.Spec.Ports[1].Name).To(Equal("metrics"))

			By("setting the RedisRS as the owner")
			rr := &cachev1alpha1.RedisRS{}
			Expect(k8sClient.Get(ctx, typeNamespacedName, rr)).To(Succeed())
			Expect(metav1.IsControlledBy(sts, rr)).To(BeTrue())
			Expect(rr.Status.Endpoint).To(Equal(resourceName + ":6969"))

		})
	})
})
