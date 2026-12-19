// Package nolint shows a //nolint directive on the second registration's line
// silencing only that diagnostic.
package nolint

import (
	"go.temporal.io/sdk/worker"

	"registrationfixtures/payments"
)

func register(w worker.Worker) {
	w.RegisterActivity(payments.Notify)
	w.RegisterActivity(payments.Notify) //nolint:temporalcheck // registered twice on purpose
	w.RegisterWorkflow(payments.RenewalWorkflow)
	w.RegisterWorkflow(payments.RenewalWorkflow) // want `workflow "RenewalWorkflow" is already registered`
}
