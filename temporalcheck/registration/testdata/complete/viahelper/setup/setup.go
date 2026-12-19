// Package setup registers workflows on a worker it is given; what those
// workflows execute travels with the registration fact.
package setup

import (
	"go.temporal.io/sdk/worker"

	"registrationfixtures/renewals"
)

// Workflows registers the renewal workflows.
func Workflows(w worker.WorkflowRegistry) { // want Workflows:"registers 1 target\\(s\\) on 1 worker parameter\\(s\\)"
	w.RegisterWorkflow(renewals.NotifyWorkflow)
}
