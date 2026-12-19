// want package:"reaches the Temporal SDK"

// Package nolint proves a //nolint:temporalcheck directive on the
// ExecuteActivity line silences that diagnostic, and only that one.
package nolint

import (
	"context"
	"time"

	"go.temporal.io/sdk/workflow"
)

func charge(ctx context.Context) error { return nil }

func payment(ctx workflow.Context) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{HeartbeatTimeout: time.Minute})
	workflow.ExecuteActivity(ctx, charge) //nolint:temporalcheck // charge is short; the timeout is kept for a planned change
	workflow.ExecuteActivity(ctx, charge) // want `activity "charge" never calls activity.RecordHeartbeat`
	return nil
}
