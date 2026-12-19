// want package:"reaches the Temporal SDK"

// Package ctxlike passes the activity's context on inside ledger's context
// types: an interface that embeds context.Context and a struct that wraps one.
// Each is a context, so a call through a func value that receives one, or one
// sent on a channel, may heartbeat. So does a reporter put on the context,
// which package context keeps in a literal with it. A call that receives no
// context does not.
package ctxlike

import (
	"context"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/workflow"

	"heartbeatfixtures/ledger"
)

type TransferActivities struct {
	steps    []func(c ledger.Context, n int) error
	audit    func(s ledger.Scope) error
	scopes   chan ledger.Scope
	tally    func(n int) error
	reporter ledger.Syncer
}

func newTransferActivities() *TransferActivities {
	return &TransferActivities{steps: []func(ledger.Context, int) error{charge}}
}

func charge(c ledger.Context, n int) error {
	activity.RecordHeartbeat(c, n)
	return nil
}

// Run hands an interface that embeds context.Context to each step.
func (a *TransferActivities) Run(ctx context.Context) error { // want Run:"may heartbeat"
	c := ledger.WithTenant(ctx, "payments")
	for i, step := range a.steps {
		if err := step(c, i); err != nil {
			return err
		}
	}
	return nil
}

// Audit hands a struct wrapping the context to a func value.
func (a *TransferActivities) Audit(ctx context.Context) error { // want Audit:"may heartbeat"
	return a.audit(ledger.NewScope(ctx, "payments"))
}

// Publish sends the wrapper to whoever receives it.
func (a *TransferActivities) Publish(ctx context.Context) error { // want Publish:"may heartbeat"
	a.scopes <- ledger.NewScope(ctx, "payments")
	return nil
}

type reporterKey struct{}

// Report hands its reporter on with the context to whatever it calls.
func (a *TransferActivities) Report(ctx context.Context) error { // want Report:"may heartbeat"
	return ledger.Post(context.WithValue(ctx, reporterKey{}, a.reporter))
}

// Tally's func value receives no context.
func (a *TransferActivities) Tally(ctx context.Context) error { return a.tally(3) }

func transfer(ctx workflow.Context) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: time.Hour,
		HeartbeatTimeout:    time.Minute,
	})
	a := newTransferActivities()
	workflow.ExecuteActivity(ctx, a.Run)
	workflow.ExecuteActivity(ctx, a.Audit)
	workflow.ExecuteActivity(ctx, a.Publish)
	workflow.ExecuteActivity(ctx, a.Report)
	workflow.ExecuteActivity(ctx, a.Tally) // want `activity "Tally" never calls activity.RecordHeartbeat`
	return nil
}
