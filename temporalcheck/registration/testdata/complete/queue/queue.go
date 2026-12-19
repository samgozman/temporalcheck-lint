// Package queue registers a workflow from a package that routes activities by
// task queue: only the execution whose options are in view is checked.
package queue

import (
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"registrationfixtures/complete/queue/flows"
)

func main() {
	var c client.Client
	w := worker.New(c, "payments", worker.Options{})
	w.RegisterWorkflow(flows.ChargeWorkflow) // want `workflow "ChargeWorkflow" executes activity "Reconcile"`
}
