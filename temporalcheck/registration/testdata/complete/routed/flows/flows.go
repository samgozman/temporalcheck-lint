// want package:"sets TaskQueue \\(activity true, child false\\)"

// Package flows routes its activities to another task queue, then hands the
// context to helpers in another package.
package flows

import (
	"go.temporal.io/sdk/workflow"

	"registrationfixtures/complete/routed/steps"
)

// SettleWorkflow's activities run on the ledger queue's worker, whether the
// helper sets inline options without a queue or none. Its child workflow
// stays on this worker's queue.
func SettleWorkflow(ctx workflow.Context) error { // want SettleWorkflow:"executes 1 target\\(s\\)"
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{TaskQueue: "ledger"})
	if err := steps.Charge(ctx); err != nil {
		return err
	}
	if err := steps.Refund(ctx); err != nil {
		return err
	}
	return steps.Audit(ctx)
}
