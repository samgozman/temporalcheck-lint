// Package nolint: every completeness diagnostic is reported, and
// golangci-lint drops the one a //nolint covers. The suggested fix skips what
// the silenced workflow executes and rides on a diagnostic that survives.
package nolint

import (
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"registrationfixtures/payments"
	"registrationfixtures/renewals"
)

func main() {
	var c client.Client
	acts := &payments.TransferActivities{}
	w := worker.New(c, "payments", worker.Options{})
	w.RegisterWorkflow(renewals.RenewalWorkflow)       //nolint:temporalcheck // the ledger worker runs these // want `workflow "RenewalWorkflow" executes 2 targets`
	w.RegisterWorkflow(renewals.MethodWorkflows{}.Run) // want `workflow "Run" executes activity "Lookup"`
	w.RegisterActivity(acts.Charge)
}
