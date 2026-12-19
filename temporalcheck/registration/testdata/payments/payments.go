// Package payments holds the activities and workflows the worker fixtures
// register. It reports nothing itself.
package payments

import (
	"context"

	"go.temporal.io/sdk/workflow"
)

type TransferActivities struct{}

func (*TransferActivities) Charge(ctx context.Context, amount int64) error { return nil }
func (*TransferActivities) Refund(ctx context.Context, amount int64) error { return nil }
func (*TransferActivities) Lookup(ctx context.Context) (string, error)     { return "", nil }
func (*TransferActivities) helper(ctx context.Context) error               { return nil }
func (*TransferActivities) NotAnActivity(ctx context.Context)              {}
func (*TransferActivities) TooManyResults() (int, string, error)           { return 0, "", nil }

// LedgerActivities has its own Charge: registering both panics, because the
// SDK keys on the bare method name.
type LedgerActivities struct{}

func (*LedgerActivities) Charge(ctx context.Context, amount int64) error { return nil }

type audit struct{}

func (*audit) Record(ctx context.Context) error { return nil }

// ReportActivities embeds audit, so Record is promoted into its method set.
type ReportActivities struct{ *audit }

func (*ReportActivities) Summarize(ctx context.Context) error { return nil }

func Notify(ctx context.Context) error { return nil }

func RenewalWorkflow(ctx workflow.Context) error { return nil }

func TransferWorkflow(ctx workflow.Context, id string) error { return nil }

// AuditWorkflow executes an unexported method: only this package can name it,
// so no fix in another package can register it.
func AuditWorkflow(ctx workflow.Context) error {
	return workflow.ExecuteActivity(ctx, (&TransferActivities{}).helper).Get(ctx, nil)
}
