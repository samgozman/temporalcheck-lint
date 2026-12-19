// Package viahelper registers workflows through a helper in another package.
package viahelper

import (
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"registrationfixtures/complete/viahelper/setup"
	"registrationfixtures/payments"
)

func main() {
	var c client.Client
	w := worker.New(c, "payments", worker.Options{})
	setup.Workflows(w) // want `setup.Workflows: workflow "NotifyWorkflow" \(registered at setup/setup.go:13\) executes activity "Notify" \(renewals/renewals.go:39\) that is not registered on worker "w"`
	w.RegisterActivity((&payments.LedgerActivities{}).Charge)
}

func covered(c client.Client) {
	w := worker.New(c, "payments", worker.Options{})
	setup.Workflows(w)
	w.RegisterActivity(payments.Notify)
}
