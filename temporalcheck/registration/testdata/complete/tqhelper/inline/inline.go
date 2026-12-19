// Package inline routes only inline, in the context argument, so the rest of
// its executions stay on this worker.
package inline

import (
	"go.temporal.io/sdk/workflow"

	"registrationfixtures/payments"
)

var transfers *payments.TransferActivities

func InlineWorkflow(ctx workflow.Context) error { // want InlineWorkflow:"executes 1 target\\(s\\)"
	_ = workflow.ExecuteActivity(workflow.WithTaskQueue(ctx, "ledger"), transfers.Charge).Get(ctx, nil)
	_ = workflow.ExecuteChildWorkflow(workflow.WithWorkflowTaskQueue(ctx, "ledger"), "AuditWorkflow").Get(ctx, nil)
	_ = workflow.ExecuteChildWorkflow(workflow.WithChildOptions(ctx, workflow.ChildWorkflowOptions{Namespace: "billing"}), "BillingWorkflow").Get(ctx, nil)
	return workflow.ExecuteActivity(ctx, transfers.Refund).Get(ctx, nil)
}
