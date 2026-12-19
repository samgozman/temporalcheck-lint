// want package:"sets TaskQueue \\(activity false, child true\\)"

// Package childroute routes its child workflows with
// workflow.WithWorkflowTaskQueue.
package childroute

import (
	"go.temporal.io/sdk/workflow"

	"registrationfixtures/payments"
)

var transfers *payments.TransferActivities

func ChildRoutedWorkflow(ctx workflow.Context) error { // want ChildRoutedWorkflow:"executes 1 target\\(s\\)"
	ctx = workflow.WithWorkflowTaskQueue(ctx, "ledger")
	_ = workflow.ExecuteChildWorkflow(ctx, "AuditWorkflow").Get(ctx, nil)
	return workflow.ExecuteActivity(ctx, transfers.Refund).Get(ctx, nil)
}
