// Package steps holds a workflow helper in its own package: what it executes
// reaches the workflows that call it through a fact.
package steps

import (
	"go.temporal.io/sdk/workflow"

	"registrationfixtures/payments"
)

var ledger *payments.LedgerActivities

// Settle charges the ledger. It is a helper, not a workflow, but it is
// exported, so it carries what it executes.
func Settle(ctx workflow.Context) error { // want Settle:"executes 1 target\\(s\\)"
	return workflow.ExecuteActivity(ctx, ledger.Charge, int64(1)).Get(ctx, nil)
}
