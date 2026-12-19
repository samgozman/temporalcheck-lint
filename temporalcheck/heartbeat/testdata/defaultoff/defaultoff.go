// Package defaultoff proves that the analyzer is opt-in: left unset it reports
// nothing and exports no facts, even on a timeout set for an activity that
// never heartbeats.
package defaultoff

import (
	"context"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/workflow"
)

func Charge(ctx context.Context) error { return nil }

func Upload(ctx context.Context) error {
	activity.RecordHeartbeat(ctx)
	return nil
}

func payment(ctx workflow.Context) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{HeartbeatTimeout: time.Minute})
	return workflow.ExecuteActivity(ctx, Charge).Get(ctx, nil)
}
