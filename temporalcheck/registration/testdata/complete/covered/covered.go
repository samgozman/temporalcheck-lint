// Package covered registers everything its workflows execute, in every form
// that satisfies the SDK's name lookup.
package covered

import (
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"registrationfixtures/payments"
	"registrationfixtures/renewals"
)

func main() {
	var c client.Client
	w := worker.New(c, "payments", worker.Options{})
	w.RegisterWorkflow(renewals.RenewalWorkflow)
	w.RegisterWorkflow(renewals.NotifyWorkflow)
	w.RegisterWorkflow(payments.TransferWorkflow)
	// The struct registers Charge, Refund and Lookup; the ledger's Charge
	// shares the name, so the struct covers it too.
	w.RegisterActivity(&payments.TransferActivities{})
	// Registered under another name, the function is still found by its own.
	w.RegisterActivityWithOptions(payments.Notify, activity.RegisterOptions{Name: "notify-v2"})
}
