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
	"fmt"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appsv1alpha1 "github.com/siddimore/codeupgrade-operator/api/v1alpha1"
)

type recordingUpgradeQueue struct {
	messages []UpgradeMessage
}

func (q *recordingUpgradeQueue) SendUpgrade(
	_ context.Context,
	msg UpgradeMessage,
) error {
	q.messages = append(q.messages, msg)
	return nil
}

var _ = Describe("LedgerCodeUpgrade Controller", func() {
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
		ledgercodeupgrade := &appsv1alpha1.LedgerCodeUpgrade{}

		BeforeEach(func() {
			By("Creating the custom resource for the Kind LedgerCodeUpgrade")
			err := k8sClient.Get(ctx, typeNamespacedName, ledgercodeupgrade)
			if err != nil && errors.IsNotFound(err) {
				resource := &appsv1alpha1.LedgerCodeUpgrade{
					ObjectMeta: metav1.ObjectMeta{
						Name:      resourceName,
						Namespace: resourceNamespace,
					},
					Spec: appsv1alpha1.LedgerCodeUpgradeSpec{
						CurrentVersion: "1.0.0",
						TargetVersion:  "1.1.0",
					},
				}
				Expect(k8sClient.Create(ctx, resource)).To(Succeed())
			}
		})

		AfterEach(func() {
			resource := &appsv1alpha1.LedgerCodeUpgrade{}
			err := k8sClient.Get(ctx, typeNamespacedName, resource)
			Expect(err).NotTo(HaveOccurred())

			By("Cleaning up the LedgerCodeUpgrade resource")
			Expect(k8sClient.Delete(ctx, resource)).To(Succeed())
		})

		It("should successfully reconcile the resource", func() {
			By("Reconciling the created resource")
			queue := &recordingUpgradeQueue{}
			controllerReconciler := &LedgerCodeUpgradeReconciler{
				Client: k8sClient,
				Scheme: k8sClient.Scheme(),
				Queue:  queue,
			}

			result, err := controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(result.RequeueAfter).To(Equal(10 * time.Second))

			Eventually(func() error {
				resource := &appsv1alpha1.LedgerCodeUpgrade{}
				if err := k8sClient.Get(ctx, typeNamespacedName, resource); err != nil {
					return err
				}
				if resource.Status.Phase != phaseQueued {
					return fmt.Errorf("unexpected phase %q", resource.Status.Phase)
				}
				if resource.Status.RequestID == "" {
					return fmt.Errorf("request ID was not set")
				}
				if resource.Status.ObservedGeneration != resource.Generation {
					return fmt.Errorf("unexpected observed generation %d", resource.Status.ObservedGeneration)
				}
				if resource.Status.Message != "Upgrade request successfully queued" {
					return fmt.Errorf("unexpected message %q", resource.Status.Message)
				}

				return nil
			}).Should(Succeed())

			Expect(queue.messages).To(HaveLen(1))
			Expect(queue.messages[0].RequestID).NotTo(BeEmpty())
			Expect(queue.messages[0].Namespace).To(Equal(resourceNamespace))
			Expect(queue.messages[0].LedgerName).To(Equal(resourceName))
			Expect(queue.messages[0].CurrentVersion).To(Equal("1.0.0"))
			Expect(queue.messages[0].TargetVersion).To(Equal("1.1.0"))
		})
	})
})
