// want package:"reaches the Temporal SDK"

// Package flagged holds every shape that must be reported: an ExecuteActivity
// whose options set a HeartbeatTimeout for an activity that never calls
// activity.RecordHeartbeat, however the options and the activity are spelled.
package flagged

import (
	"context"
	"time"

	"go.temporal.io/sdk/workflow"
	wf "go.temporal.io/sdk/workflow"

	"heartbeatfixtures/ledger"
	"heartbeatfixtures/payments"
)

const heartbeatEvery = 30 * time.Second

// heartbeatSlack is no constant, and no parameter of the workflow reading it.
var heartbeatSlack = 2 * heartbeatEvery

// sharedOptions is unexported and never changed, so it stands for its literal.
var sharedOptions = workflow.ActivityOptions{
	StartToCloseTimeout: time.Hour,
	HeartbeatTimeout:    time.Minute,
}

// reportOptions's parameters feed other fields; the timeout is fixed.
func reportOptions(_ string, timeout time.Duration) workflow.ActivityOptions {
	return workflow.ActivityOptions{
		StartToCloseTimeout: timeout,
		HeartbeatTimeout:    heartbeatEvery,
	}
}

func OptionsShapes(ctx workflow.Context) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: time.Hour,
		HeartbeatTimeout:    time.Minute,
	})
	workflow.ExecuteActivity(ctx, payments.Charge, 10) // want `activity "Charge" never calls activity.RecordHeartbeat, so the HeartbeatTimeout set at flagged/flagged.go:41 can't work as intended; heartbeat from the activity or drop the timeout \(heartbeat\)`

	opts := workflow.ActivityOptions{
		StartToCloseTimeout: time.Hour,
		HeartbeatTimeout:    heartbeatSlack,
	}
	local := workflow.WithActivityOptions(ctx, opts)
	if err := workflow.ExecuteActivity(local, payments.Charge, 10).Get(local, nil); err != nil { // want `HeartbeatTimeout set at flagged/flagged.go:47 can't`
		return err
	}

	shared := workflow.WithActivityOptions(ctx, sharedOptions)
	workflow.ExecuteActivity(shared, payments.Charge, 10) // want `set at flagged/flagged.go:27 can't`

	workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, reportOptions("reports", time.Hour)), payments.Charge, 10) // want `set at flagged/flagged.go:34 can't`

	workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, (workflow.ActivityOptions{HeartbeatTimeout: heartbeatEvery})), payments.Charge, 10) // want `set at flagged/flagged.go:59 can't`

	// A positional literal is read by field index.
	positional := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		"payments", 0, 0, time.Hour,
		time.Minute,
		nil,
	})
	workflow.ExecuteActivity(positional, payments.Charge, 10) // want `set at flagged/flagged.go:64 can't`

	// An aliased import resolves the same.
	actx := wf.WithActivityOptions(ctx, wf.ActivityOptions{HeartbeatTimeout: time.Minute})
	wf.ExecuteActivity(actx, payments.Charge, 10) // want `set at flagged/flagged.go:70 can't`

	// Setting the child workflow ID keeps the activity options on the context.
	idctx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{HeartbeatTimeout: time.Minute})
	idctx = workflow.WithWorkflowID(idctx, "renewal")
	workflow.ExecuteActivity(idctx, payments.Charge, 10) // want `set at flagged/flagged.go:74 can't`
	return nil
}

// archive is a plain function activity in this package. A conversion given
// its context is no call we can't follow, and a context kept in a local
// variable, derived or waited on stays in view.
func archive(ctx context.Context) error {
	c, cancel := context.WithCancel(context.Context(ctx))
	defer cancel()
	var last context.Context
	last = c
	_ = last
	<-c.Done()
	return nil
}

// ReconcileActivities methods call each other in a cycle, none heartbeating,
// and make interface calls that receive no context.
type ReconcileActivities struct {
	clock interface{ Now() time.Time }
}

func (a *ReconcileActivities) Match(ctx context.Context, n int) error {
	_ = a.clock.Now()
	func(context.Context) {}(ctx) // a literal called in place is read in place
	if n > 0 {
		return a.Retry(ctx, n-1)
	}
	return nil
}

func (a *ReconcileActivities) Retry(ctx context.Context, n int) error { return a.Match(ctx, n) }

// syncLedger calls into a package that can't see the SDK: its call through an
// interface it owns is not held against this activity, which hands it only a
// context and an error. Nor is a step that is a function or a literal.
func syncLedger(ctx context.Context) error {
	if err := ledger.Each(ctx, ledger.Post); err != nil {
		return ledger.Flush(ctx, err)
	}
	return ledger.Each(ctx, func(context.Context) error { return nil })
}

func process[T any](ctx context.Context, v T) error { return nil }

func TargetShapes(ctx workflow.Context) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{HeartbeatTimeout: time.Minute})

	var transfers *payments.TransferActivities
	workflow.ExecuteActivity(ctx, transfers.Refund) // want `activity "Refund" never calls activity.RecordHeartbeat, so the HeartbeatTimeout set at flagged/flagged.go:123`

	workflow.ExecuteActivity(ctx, archive) // want `activity "archive" never calls`

	reconcile := &ReconcileActivities{}
	workflow.ExecuteActivity(ctx, reconcile.Match, 3) // want `activity "Match" never calls`

	workflow.ExecuteActivity(ctx, (*ReconcileActivities).Retry, 3) // want `activity "Retry" never calls`

	workflow.ExecuteActivity(ctx, syncLedger) // want `activity "syncLedger" never calls`

	workflow.ExecuteActivity(ctx, process[int], 1) // want `activity "process" never calls`

	future := workflow.ExecuteActivity(ctx, ledger.Post) // want `activity "Post" never calls`
	return future.Get(ctx, nil)
}
