// Package nolint silences a completeness diagnostic on the registration line.
package nolint

import (
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"registrationfixtures/renewals"
)

func main() {
	var c client.Client
	w := worker.New(c, "payments", worker.Options{})
	w.RegisterWorkflow(renewals.NotifyWorkflow) //nolint:temporalcheck // Notify runs on a sidecar worker on this queue
	w.RegisterWorkflow(renewals.LocalWorkflow)  // want `workflow "LocalWorkflow" executes activity "Lookup"`
}
