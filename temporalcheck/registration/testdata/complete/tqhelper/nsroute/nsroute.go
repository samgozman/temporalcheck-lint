// want package:"sets TaskQueue \\(activity false, child true\\)"

// Package nsroute sends child workflows to another namespace, whose workers
// serve them.
package nsroute

import (
	"go.temporal.io/sdk/workflow"

	"registrationfixtures/payments"
)

var transfers *payments.TransferActivities

func inNamespace(o *workflow.ChildWorkflowOptions) {
	o.WorkflowID = "billing-run"
	o.Namespace = "billing"
}

func NamespaceWorkflow(ctx workflow.Context) error { // want NamespaceWorkflow:"executes 1 target\\(s\\)"
	o := workflow.ChildWorkflowOptions{}
	inNamespace(&o)
	_ = workflow.ExecuteChildWorkflow(workflow.WithChildOptions(ctx, o), "BillingWorkflow").Get(ctx, nil)
	return workflow.ExecuteActivity(ctx, transfers.Refund).Get(ctx, nil)
}
