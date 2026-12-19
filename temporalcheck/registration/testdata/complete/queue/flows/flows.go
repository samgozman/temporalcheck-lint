// want package:"sets TaskQueue \\(activity true, child true\\)"

// Package flows sets a TaskQueue on activity options somewhere, so an
// activity whose options aren't in view may run on another worker; child
// workflows here are unaffected.
package flows

import (
	"go.temporal.io/sdk/workflow"

	"registrationfixtures/payments"
)

var transfers *payments.TransferActivities

var routed = workflow.ActivityOptions{TaskQueue: "ledger"}

// ChargeWorkflow's options come from a variable: we can't tell its queue.
func ChargeWorkflow(ctx workflow.Context) error { // want ChargeWorkflow:"executes 1 target\\(s\\)"
	ctx = workflow.WithActivityOptions(ctx, routed)
	_ = workflow.ExecuteActivity(ctx, transfers.Charge).Get(ctx, nil)
	// An inline literal without a TaskQueue keeps the context's queue, so it
	// decides nothing either.
	_ = workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, workflow.ActivityOptions{}), transfers.Refund).Get(ctx, nil)
	// A local activity carries no task queue: it runs here, so by name it counts.
	_ = workflow.ExecuteLocalActivity(ctx, "Reconcile").Get(ctx, nil)
	return nil
}

func setQueue(o *workflow.ChildWorkflowOptions) { o.TaskQueue = "ledger" }

// positional sets every field, TaskQueue included, without naming it.
var positional = workflow.ChildWorkflowOptions{"", "renewal", "ledger"}
