// Package renewals holds workflows that execute activities and child workflows
// in the shapes worker code meets in practice.
package renewals

import (
	"go.temporal.io/sdk/workflow"

	"registrationfixtures/payments"
	"registrationfixtures/renewals/steps"
)

// transfers is never set: a typed nil is enough to name the method values the
// SDK resolves by name.
var transfers *payments.TransferActivities

// RenewalWorkflow executes directly, through a same-package helper, and
// through a helper in another package.
func RenewalWorkflow(ctx workflow.Context) error { // want RenewalWorkflow:"executes 4 target\\(s\\)"
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{})
	if err := workflow.ExecuteActivity(ctx, transfers.Charge, int64(1)).Get(ctx, nil); err != nil {
		return err
	}
	if err := refund(ctx); err != nil {
		return err
	}
	if err := steps.Settle(ctx); err != nil {
		return err
	}
	return workflow.ExecuteChildWorkflow(ctx, payments.TransferWorkflow, "id").Get(ctx, nil)
}

func refund(ctx workflow.Context) error {
	return workflow.ExecuteActivity(ctx, transfers.Refund, int64(1)).Get(ctx, nil)
}

// NotifyWorkflow executes by registered name: a constant string resolves to
// that name exactly.
func NotifyWorkflow(ctx workflow.Context) error { // want NotifyWorkflow:"executes 1 target\\(s\\)"
	return workflow.ExecuteActivity(ctx, "Notify").Get(ctx, nil)
}

// LocalWorkflow runs local activities: by function they need no registration,
// by name they do.
func LocalWorkflow(ctx workflow.Context) error { // want LocalWorkflow:"executes 1 target\\(s\\)"
	_ = workflow.ExecuteLocalActivity(ctx, transfers.Lookup).Get(ctx, nil)
	return workflow.ExecuteLocalActivity(ctx, "Lookup").Get(ctx, nil)
}

// RoutedWorkflow sends its activity and child to another task queue inline,
// so another worker runs them.
func RoutedWorkflow(ctx workflow.Context) error {
	_ = workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, workflow.ActivityOptions{TaskQueue: "ledger"}), transfers.Charge).Get(ctx, nil)
	return workflow.ExecuteChildWorkflow(workflow.WithChildOptions(ctx, workflow.ChildWorkflowOptions{TaskQueue: "ledger"}), payments.TransferWorkflow, "id").Get(ctx, nil)
}

// SameQueueWorkflow sets options inline without a TaskQueue (or an empty one),
// so the same worker runs them.
func SameQueueWorkflow(ctx workflow.Context) error { // want SameQueueWorkflow:"executes 2 target\\(s\\)"
	_ = workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, workflow.ActivityOptions{TaskQueue: ""}), transfers.Refund).Get(ctx, nil)
	return workflow.ExecuteChildWorkflow(workflow.WithChildOptions(ctx, workflow.ChildWorkflowOptions{WorkflowID: "x"}), payments.RenewalWorkflow).Get(ctx, nil)
}

// UnknownWorkflow executes targets we can't name: a func value and a string
// variable. They are skipped one by one.
func UnknownWorkflow(ctx workflow.Context, fn func() error, name string) error {
	_ = workflow.ExecuteActivity(ctx, fn).Get(ctx, nil)
	return workflow.ExecuteActivity(ctx, name).Get(ctx, nil)
}

// RecursiveWorkflow calls helpers that call each other.
func RecursiveWorkflow(ctx workflow.Context) error { // want RecursiveWorkflow:"executes 1 target\\(s\\)"
	return ping(ctx, 3)
}

func ping(ctx workflow.Context, n int) error {
	if n == 0 {
		return workflow.ExecuteActivity(ctx, payments.Notify).Get(ctx, nil)
	}
	return pong(ctx, n-1)
}

func pong(ctx workflow.Context, n int) error { return ping(ctx, n) }

// MethodWorkflows registers a workflow as a method value.
type MethodWorkflows struct{}

func (MethodWorkflows) Run(ctx workflow.Context) error { // want Run:"executes 1 target\\(s\\)"
	return workflow.ExecuteActivity(ctx, transfers.Lookup).Get(ctx, nil)
}

// OddWorkflow executes through shapes the analyzer must not trip on: two
// executions on one line, contexts built by a local helper or by the helper
// for the other kind, and methods of an unnamed interface or of error.
func OddWorkflow(ctx workflow.Context, anon interface{ Ping() error }, err error) error { // want OddWorkflow:"executes 6 target\\(s\\)"
	_, _ = workflow.ExecuteActivity(ctx, transfers.Refund), workflow.ExecuteActivity(ctx, transfers.Charge)
	_ = workflow.ExecuteActivity(wrap(ctx, 1), payments.Notify)
	_ = workflow.ExecuteChildWorkflow(workflow.WithActivityOptions(ctx, workflow.ActivityOptions{}), payments.TransferWorkflow)
	_ = workflow.ExecuteActivity(ctx, anon.Ping)
	return workflow.ExecuteActivity(ctx, err.Error).Get(ctx, nil)
}

func wrap(ctx workflow.Context, _ int) workflow.Context { return ctx }
