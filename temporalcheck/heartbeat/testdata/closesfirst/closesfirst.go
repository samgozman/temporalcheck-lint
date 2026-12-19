// want package:"reaches the Temporal SDK"

// Package closesfirst pins the timeout comparison: a constant HeartbeatTimeout
// no shorter than a constant StartToCloseTimeout or ScheduleToCloseTimeout can
// never fire first, so it is not reported. Anything shorter, unset or not
// constant still is.
package closesfirst

import (
	"time"

	"go.temporal.io/sdk/workflow"

	"heartbeatfixtures/payments"
)

// heartbeatSlack is not a constant.
var heartbeatSlack = time.Minute

func Transfer(ctx workflow.Context, timeout time.Duration) error {
	equal := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		HeartbeatTimeout:    time.Minute,
	})
	workflow.ExecuteActivity(equal, payments.Charge, 10)

	longer := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		HeartbeatTimeout:    time.Hour,
	})
	workflow.ExecuteActivity(longer, payments.Charge, 10)

	schedule := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		ScheduleToCloseTimeout: 10 * time.Minute,
		HeartbeatTimeout:       10 * time.Minute,
	})
	workflow.ExecuteActivity(schedule, payments.Charge, 10)

	positional := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		"payments", 0, 0, time.Minute,
		time.Hour,
		nil,
	})
	workflow.ExecuteActivity(positional, payments.Charge, 10)

	shorter := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		ScheduleToCloseTimeout: time.Hour,
		StartToCloseTimeout:    30 * time.Minute,
		HeartbeatTimeout:       time.Minute,
	})
	workflow.ExecuteActivity(shorter, payments.Charge, 10) // want `activity "Charge" never calls activity.RecordHeartbeat, so the HeartbeatTimeout set at closesfirst/closesfirst.go:49`

	unset := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 0,
		HeartbeatTimeout:    time.Hour,
	})
	workflow.ExecuteActivity(unset, payments.Charge, 10) // want `set at closesfirst/closesfirst.go:55 can't`

	// The parameter feeds the other timeout only, which may be anything.
	variable := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: timeout,
		HeartbeatTimeout:    time.Hour,
	})
	workflow.ExecuteActivity(variable, payments.Charge, 10) // want `set at closesfirst/closesfirst.go:62 can't`

	slack := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: time.Second,
		HeartbeatTimeout:    heartbeatSlack,
	})
	workflow.ExecuteActivity(slack, payments.Charge, 10) // want `set at closesfirst/closesfirst.go:68 can't`
	return nil
}
