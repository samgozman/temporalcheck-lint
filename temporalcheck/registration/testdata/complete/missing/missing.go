// Package missing is a worker that registers its workflows but not everything
// they execute: every run of those workflows fails.
package missing

import (
	"context"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"registrationfixtures/payments"
	"registrationfixtures/renewals"
)

func main() {
	var c client.Client
	acts := &payments.TransferActivities{}
	w := worker.New(c, "payments", worker.Options{})
	w.RegisterWorkflow(renewals.RenewalWorkflow)   // want `RegisterWorkflow: workflow "RenewalWorkflow" executes 2 targets not registered on worker "w": child workflow "TransferWorkflow" \(renewals/renewals.go:29\), activity "Refund" \(renewals/renewals.go:33\); each fails at run time \(require-complete\)`
	w.RegisterWorkflow(renewals.SameQueueWorkflow) // want `workflow "SameQueueWorkflow" executes activity "Refund"`
	w.RegisterWorkflow(renewals.NotifyWorkflow)    // want `workflow "NotifyWorkflow" executes activity "Notify" \(renewals/renewals.go:39\)`
	w.RegisterWorkflow(renewals.LocalWorkflow)     // want `workflow "LocalWorkflow" executes activity "Lookup" \(renewals/renewals.go:46\)`
	w.RegisterWorkflow(renewals.RoutedWorkflow)
	w.RegisterWorkflow(renewals.UnknownWorkflow)
	w.RegisterWorkflow(renewals.MethodWorkflows{}.Run) // want `workflow "Run" executes activity "Lookup"`
	w.RegisterActivity(acts.Charge)
}

// opaqueOptions: a workflow registered with options we cannot read makes the
// worker's workflow names unknown, so a second worker is checked on its own.
func opaqueOptions(c client.Client) {
	w := worker.New(c, "payments", worker.Options{})
	w.RegisterWorkflowWithOptions(renewals.RecursiveWorkflow, workflowOpts) // options we can't read
	w2 := worker.New(c, "payments", worker.Options{})
	w2.RegisterWorkflow(renewals.RecursiveWorkflow) // want `workflow "RecursiveWorkflow" executes activity "Notify"`
}

type deps struct{ acts *payments.TransferActivities }

// nestedReceiver: the fix reuses a field path as the receiver; a local
// function registers fine but offers no qualifier to reach a sibling; an
// unexported method of another package can't be registered from here.
func nestedReceiver(c client.Client, d deps) {
	w := worker.New(c, "payments", worker.Options{})
	w.RegisterWorkflow(renewals.SameQueueWorkflow) // want `workflow "SameQueueWorkflow" executes 2 targets not registered on worker "w": activity "Refund" \(renewals/renewals.go:\d+\), child workflow "RenewalWorkflow" \(renewals/renewals.go:\d+\); each fails at run time \(require-complete\)`
	w.RegisterWorkflow(payments.AuditWorkflow)     // want `workflow "AuditWorkflow" executes activity "helper"`
	w.RegisterActivity(d.acts.Charge)
	w.RegisterActivity(localActivity)
}

func localActivity(ctx context.Context) error { return nil }

// childOnly: the one missing target is a child workflow.
func childOnly(c client.Client) {
	acts := &payments.TransferActivities{}
	w := worker.New(c, "payments", worker.Options{})
	w.RegisterWorkflow(renewals.SameQueueWorkflow) // want `workflow "SameQueueWorkflow" executes child workflow "RenewalWorkflow" \(renewals/renewals.go:\d+\) that is not registered on worker "w"; the child's workflow task fails on every attempt \(require-complete\)`
	w.RegisterActivity(acts.Refund)
}
