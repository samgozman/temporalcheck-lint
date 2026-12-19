// Package routed registers a workflow whose activities a helper in another
// package executes on a context the workflow routed to another queue.
package routed

import (
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"registrationfixtures/complete/routed/flows"
)

func main() {
	var c client.Client
	w := worker.New(c, "payments", worker.Options{})
	w.RegisterWorkflow(flows.SettleWorkflow) // want `workflow "SettleWorkflow" executes child workflow "AuditWorkflow"`
}
