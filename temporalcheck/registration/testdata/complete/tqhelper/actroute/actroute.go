// want package:"sets TaskQueue \\(activity true, child false\\)"

// Package actroute routes its activities with workflow.WithTaskQueue.
package actroute

import (
	"go.temporal.io/sdk/workflow"

	"registrationfixtures/payments"
)

var transfers *payments.TransferActivities

func ActivityRoutedWorkflow(ctx workflow.Context) error { // want ActivityRoutedWorkflow:"executes 1 target\\(s\\)"
	ctx = workflow.WithTaskQueue(ctx, "ledger")
	_ = workflow.ExecuteActivity(ctx, transfers.Charge).Get(ctx, nil)
	return workflow.ExecuteChildWorkflow(ctx, "AuditWorkflow").Get(ctx, nil)
}
