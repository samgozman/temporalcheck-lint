// want package:"reaches the Temporal SDK"

// Package async completes activities asynchronously: whatever holds the task
// token heartbeats through the client, so neither activity is reported.
package async

import (
	"context"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/workflow"
)

var tokens = make(chan []byte, 1)

// Approve hands its token to a reviewer and returns pending.
func Approve(ctx context.Context) error { // want Approve:"may heartbeat"
	tokens <- activity.GetInfo(ctx).TaskToken
	return activity.ErrResultPending
}

// Queue only hands on its token.
func Queue(ctx context.Context) error { // want Queue:"may heartbeat"
	info := activity.GetInfo(ctx)
	tokens <- info.TaskToken
	return nil
}

func approval(ctx workflow.Context) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 24 * time.Hour,
		HeartbeatTimeout:    time.Hour,
	})
	workflow.ExecuteActivity(ctx, Approve)
	workflow.ExecuteActivity(ctx, Queue)
	return nil
}
