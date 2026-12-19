// want package:"reaches the Temporal SDK"

// Package dotimport dot-imports the workflow package: the helpers and
// ExecuteActivity still resolve to it.
package dotimport

import (
	"context"
	"time"

	. "go.temporal.io/sdk/workflow"
)

func Settle(ctx context.Context) error { return nil }

func Payment(ctx Context) error {
	ctx = WithActivityOptions(ctx, ActivityOptions{HeartbeatTimeout: time.Minute})
	ExecuteActivity(ctx, Settle) // want `activity "Settle" never calls activity.RecordHeartbeat, so the HeartbeatTimeout set at dotimport/dotimport.go:17`
	return nil
}
