// Package steps executes on whatever context it is given; it sets no task
// queue itself.
package steps

import (
	"go.temporal.io/sdk/workflow"

	"registrationfixtures/payments"
)

var transfers *payments.TransferActivities

// Charge runs on the caller's context, so on the caller's task queue.
func Charge(ctx workflow.Context) error { // want Charge:"executes 1 target\\(s\\)"
	return workflow.ExecuteActivity(ctx, transfers.Charge, int64(1)).Get(ctx, nil)
}

// Refund sets options inline but no TaskQueue: the SDK keeps the queue already
// on the context, so the caller's routing still applies.
func Refund(ctx workflow.Context) error { // want Refund:"executes 1 target\\(s\\)"
	return workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, workflow.ActivityOptions{}), transfers.Refund, int64(1)).Get(ctx, nil)
}

// Audit starts a child workflow; the caller routes only activities.
func Audit(ctx workflow.Context) error { // want Audit:"executes 1 target\\(s\\)"
	return workflow.ExecuteChildWorkflow(ctx, "AuditWorkflow").Get(ctx, nil)
}
