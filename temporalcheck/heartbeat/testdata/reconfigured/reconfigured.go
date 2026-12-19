// want package:"reaches the Temporal SDK"

// Package reconfigured runs an activity that never heartbeats only after the
// context has been reconfigured without a HeartbeatTimeout: on a later loop
// iteration, or after a goto jumps back. Which options are in force there
// depends on the path taken, so nothing is reported.
package reconfigured

import (
	"time"

	"go.temporal.io/sdk/workflow"

	"heartbeatfixtures/payments"
)

var (
	heartbeating = workflow.ActivityOptions{StartToCloseTimeout: time.Hour, HeartbeatTimeout: time.Minute}
	plain        = workflow.ActivityOptions{StartToCloseTimeout: time.Hour}
)

func transfer(ctx workflow.Context, amounts []int) error {
	c := workflow.WithActivityOptions(ctx, heartbeating)
	for i, amount := range amounts {
		if i > 0 {
			workflow.ExecuteActivity(c, payments.Charge, amount)
			continue
		}
		workflow.ExecuteActivity(c, payments.Upload)
		c = workflow.WithActivityOptions(ctx, plain)
	}
	return nil
}

func retry(ctx workflow.Context, amount int) error {
	c := workflow.WithActivityOptions(ctx, heartbeating)
	first := true
again:
	if !first {
		return workflow.ExecuteActivity(c, payments.Charge, amount).Get(ctx, nil)
	}
	workflow.ExecuteActivity(c, payments.Upload)
	c = workflow.WithActivityOptions(ctx, plain)
	first = false
	goto again
}
