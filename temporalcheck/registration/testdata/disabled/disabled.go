// Package disabled carries a duplicate that the Disabled setting silences.
package disabled

import (
	"go.temporal.io/sdk/worker"

	"registrationfixtures/payments"
)

func register(w worker.Worker) {
	w.RegisterActivity(payments.Notify)
	w.RegisterActivity(payments.Notify)
}
