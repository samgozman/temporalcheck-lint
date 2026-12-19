// Package lib holds worker-setup helpers another package calls; their
// registrations travel to the caller as facts.
package lib

import (
	"go.temporal.io/sdk/worker"

	"registrationfixtures/payments"
)

// RegisterTransfers registers the transfer activities on whatever worker it
// is given, through a nested helper.
func RegisterTransfers(r worker.Registry) { // want RegisterTransfers:"registers 2 target\\(s\\) on 1 worker parameter\\(s\\)"
	acts := &payments.TransferActivities{}
	r.RegisterActivity(acts.Charge)
	registerRefund(r)
}

func registerRefund(r worker.ActivityRegistry) {
	r.RegisterActivity((&payments.TransferActivities{}).Refund)
}

// RegisterTwice duplicates inside the helper: reported here, once, not again
// in every caller.
func RegisterTwice(w worker.Worker) { // want RegisterTwice:"registers 2 target\\(s\\) on 1 worker parameter\\(s\\)"
	w.RegisterActivity(payments.Notify)
	w.RegisterActivity(payments.Notify) // want `activity "Notify" is already registered on worker "w"`
}

// Escape hands the worker to something we can't follow.
func Escape(w worker.Worker, setup func(worker.Worker)) { // want Escape:"registers 0 target\\(s\\) on 1 worker parameter\\(s\\)"
	setup(w)
}

// Nothing takes a worker but registers nothing on it.
func Nothing(w worker.Worker) {
	_ = w.Start()
}

// Pair registers on its first worker only.
func Pair(a, b worker.Worker) { // want Pair:"registers 1 target\\(s\\) on 1 worker parameter\\(s\\)"
	a.RegisterWorkflow(payments.TransferWorkflow)
	_ = b.Start()
}

// Both registers on each of its workers.
func Both(a worker.ActivityRegistry, b worker.WorkflowRegistry) { // want Both:"registers 2 target\\(s\\) on 2 worker parameter\\(s\\)"
	a.RegisterActivity(payments.Notify)
	b.RegisterWorkflow(payments.RenewalWorkflow)
}
