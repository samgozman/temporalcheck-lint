// Package tqhelper registers workflows that route with workflow.WithTaskQueue,
// workflow.WithWorkflowTaskQueue, or a child's Namespace.
package tqhelper

import (
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"registrationfixtures/complete/tqhelper/actroute"
	"registrationfixtures/complete/tqhelper/childroute"
	"registrationfixtures/complete/tqhelper/inline"
	"registrationfixtures/complete/tqhelper/nsroute"
)

func main() {
	var c client.Client
	w := worker.New(c, "payments", worker.Options{})
	w.RegisterWorkflow(inline.InlineWorkflow)           // want `workflow "InlineWorkflow" executes activity "Refund"`
	w.RegisterWorkflow(actroute.ActivityRoutedWorkflow) // want `workflow "ActivityRoutedWorkflow" executes child workflow "AuditWorkflow"`
	w.RegisterWorkflow(childroute.ChildRoutedWorkflow)  // want `workflow "ChildRoutedWorkflow" executes activity "Refund"`
	w.RegisterWorkflow(nsroute.NamespaceWorkflow)       // want `workflow "NamespaceWorkflow" executes activity "Refund"`
}
