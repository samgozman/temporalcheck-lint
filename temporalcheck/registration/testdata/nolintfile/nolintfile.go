//nolint:temporalcheck // generated worker wiring
package nolintfile

import (
	"go.temporal.io/sdk/worker"

	"registrationfixtures/payments"
)

func register(w worker.Worker) {
	w.RegisterActivity(payments.Notify)
	w.RegisterActivity(payments.Notify)
}
