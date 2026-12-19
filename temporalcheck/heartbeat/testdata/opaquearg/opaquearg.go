// want package:"reaches the Temporal SDK"

// Package opaquearg hands values to ledger, which can't see the SDK but calls
// through func and interface values. A value holding a func or an interface
// anywhere inside it (a slice, an array, a map, a channel, a pointer, a struct
// field) may carry code that heartbeats, so the activity may heartbeat. A value
// holding only data, contexts and errors carries none, so it is reported.
package opaquearg

import (
	"context"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/workflow"

	"heartbeatfixtures/ledger"
)

type TransferActivities struct {
	steps   []ledger.Step
	byName  map[string]ledger.Step
	byStep  map[*ledger.Step]int
	pair    [2]ledger.Step
	queue   chan ledger.Step
	batch   *batch
	entries []entry
	chain   *link
}

// batch reaches a func through a nested struct field.
type batch struct {
	name  string
	hooks struct{ after ledger.Step }
}

// entry holds data, a context and an error: nothing that heartbeats.
type entry struct {
	amount int
	ctx    context.Context
	err    error
}

// link refers to itself; the walk stops there.
type link struct {
	amount int
	next   *link
}

func newTransferActivities() *TransferActivities {
	return &TransferActivities{steps: []ledger.Step{settle}}
}

func settle(ctx context.Context) error {
	activity.RecordHeartbeat(ctx)
	return nil
}

func (a *TransferActivities) Settle(ctx context.Context) error { return ledger.Run(ctx, a.steps) } // want Settle:"may heartbeat"

func (a *TransferActivities) ByName(ctx context.Context) error { return ledger.Record(ctx, a.byName) } // want ByName:"may heartbeat"

func (a *TransferActivities) ByStep(ctx context.Context) error { return ledger.Record(ctx, a.byStep) } // want ByStep:"may heartbeat"

func (a *TransferActivities) Pair(ctx context.Context) error { return ledger.Record(ctx, a.pair) } // want Pair:"may heartbeat"

func (a *TransferActivities) Queue(ctx context.Context) error { return ledger.Record(ctx, a.queue) } // want Queue:"may heartbeat"

func (a *TransferActivities) Batch(ctx context.Context) error { return ledger.Record(ctx, a.batch) } // want Batch:"may heartbeat"

func (a *TransferActivities) Entries(ctx context.Context) error { return ledger.Record(ctx, a.entries) }

func (a *TransferActivities) Chain(ctx context.Context) error { return ledger.Record(ctx, a.chain) }

func transfer(ctx workflow.Context) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: time.Hour,
		HeartbeatTimeout:    time.Minute,
	})
	a := newTransferActivities()
	workflow.ExecuteActivity(ctx, a.Settle)
	workflow.ExecuteActivity(ctx, a.ByName)
	workflow.ExecuteActivity(ctx, a.ByStep)
	workflow.ExecuteActivity(ctx, a.Pair)
	workflow.ExecuteActivity(ctx, a.Queue)
	workflow.ExecuteActivity(ctx, a.Batch)
	workflow.ExecuteActivity(ctx, a.Entries) // want `activity "Entries" never calls activity.RecordHeartbeat`
	workflow.ExecuteActivity(ctx, a.Chain)   // want `activity "Chain" never calls activity.RecordHeartbeat`
	return nil
}
