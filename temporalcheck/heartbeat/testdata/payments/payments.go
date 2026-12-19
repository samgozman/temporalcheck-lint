// want package:"reaches the Temporal SDK"

// Package payments holds activities called from the workflows in other
// fixture packages. It imports the SDK, so its exported functions carry facts:
// "heartbeats" when some path calls RecordHeartbeat, "may heartbeat" when a
// call through an interface or func value receives a context.
package payments

import (
	"context"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/workflow"
)

// Charge never heartbeats: no fact.
func Charge(ctx context.Context, amount int) error { return nil }

func Upload(ctx context.Context) error { // want Upload:"heartbeats"
	activity.RecordHeartbeat(ctx, "uploading")
	return nil
}

// Poll heartbeats through an unexported helper.
func Poll(ctx context.Context) error { // want Poll:"heartbeats"
	return beat(ctx)
}

func beat(ctx context.Context) error {
	activity.RecordHeartbeat(ctx)
	return nil
}

// Watch runs a callback it is handed, which may heartbeat.
func Watch(ctx context.Context, step func(context.Context) error) error { // want Watch:"may heartbeat"
	return step(ctx)
}

// Store is implemented somewhere we can't see.
type Store interface {
	Save(ctx context.Context) error
}

type TransferActivities struct {
	store Store
}

// Settle hands its context to an interface method.
func (a *TransferActivities) Settle(ctx context.Context) error { // want Settle:"may heartbeat"
	return a.store.Save(ctx)
}

func (a *TransferActivities) Refund(ctx context.Context) error { return nil }

// Options is defined in another package from the workflows that use it.
func Options() workflow.ActivityOptions {
	return workflow.ActivityOptions{HeartbeatTimeout: time.Minute}
}
