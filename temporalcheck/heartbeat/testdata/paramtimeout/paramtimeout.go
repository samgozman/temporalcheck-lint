// want package:"reaches the Temporal SDK"

// Package paramtimeout sets HeartbeatTimeout from what the workflow is handed:
// a field of its input or of its receiver. The caller may leave it zero, so
// it is not reported. A constant timeout beside a parameter that feeds another
// field still is.
package paramtimeout

import (
	"time"

	"go.temporal.io/sdk/workflow"

	"heartbeatfixtures/payments"
)

// TransferInput's HeartbeatTimeout is zero unless the caller opts in.
type TransferInput struct {
	Amount           int
	Timeout          time.Duration
	HeartbeatTimeout time.Duration
}

func transfer(ctx workflow.Context, in TransferInput) error {
	inline := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: time.Hour,
		HeartbeatTimeout:    in.HeartbeatTimeout,
	})
	workflow.ExecuteActivity(inline, payments.Charge, in.Amount)

	opts := workflow.ActivityOptions{
		StartToCloseTimeout: time.Hour,
		HeartbeatTimeout:    in.HeartbeatTimeout,
	}
	workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, opts), payments.Charge, in.Amount)

	fixed := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: in.Timeout,
		HeartbeatTimeout:    time.Minute,
	})
	workflow.ExecuteActivity(fixed, payments.Charge, in.Amount) // want `activity "Charge" never calls activity.RecordHeartbeat, so the HeartbeatTimeout set at paramtimeout/paramtimeout.go:39`
	return nil
}

type transferWorkflow struct {
	heartbeat time.Duration
}

func (w *transferWorkflow) run(ctx workflow.Context, amount int) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: time.Hour,
		HeartbeatTimeout:    w.heartbeat,
	})
	return workflow.ExecuteActivity(ctx, payments.Charge, amount).Get(ctx, nil)
}
