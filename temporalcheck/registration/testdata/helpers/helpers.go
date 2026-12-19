// Package helpers registers through helpers, in this package and another, so
// the duplicate only shows once the helper's registrations are known.
package helpers

import (
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"registrationfixtures/helpers/lib"
	"registrationfixtures/payments"
)

func registerRenewal(w worker.WorkflowRegistry) {
	w.RegisterWorkflow(payments.RenewalWorkflow)
}

func helperThenDirect(c client.Client) {
	w := worker.New(c, "payments", worker.Options{})
	registerRenewal(w)
	w.RegisterWorkflow(payments.RenewalWorkflow) // want `RegisterWorkflow: workflow "RenewalWorkflow" is already registered on worker "w" by payments.RenewalWorkflow at helpers/helpers.go:14`
}

func directThenCrossPackage(w worker.Worker) {
	w.RegisterActivity((&payments.TransferActivities{}).Refund)
	lib.RegisterTransfers(w) // want `lib.RegisterTransfers: activity "Refund" \(registered at lib/lib.go:20\) is already registered on worker "w" by \(&payments.TransferActivities\{\}\).Refund at helpers/helpers.go:24`
}

func helperTwice(w worker.Worker) {
	lib.RegisterTransfers(w)
	lib.RegisterTransfers(w) // want `lib.RegisterTransfers: activity "Charge" \(registered at lib/lib.go:15\) is already registered on worker "w" by acts.Charge at lib/lib.go:15 \(and 1 more name\)`
}

// helperDuplicate: the duplicate inside the helper is reported there only.
func helperDuplicate(w worker.Worker) {
	lib.RegisterTwice(w)
}

// opaqueHelpers: a helper that loses the worker, or one called through a func
// value, can't produce a duplicate.
func opaqueHelpers(w worker.Worker, setup func(worker.Worker)) {
	w.RegisterActivity(payments.Notify)
	lib.Escape(w, setup)
	setup(w)
	lib.Nothing(w)
	w.RegisterActivity((&payments.LedgerActivities{}).Charge)
}

// recursive helpers terminate.
func recursiveA(w worker.Worker, n int) {
	if n > 0 {
		recursiveB(w, n-1)
	}
}

func recursiveB(w worker.Worker, n int) {
	recursiveA(w, n)
}

// variadic helpers: a worker passed into a ...worker.Worker tail is lost; one
// passed into a ...interface{} tail can't be registered on.
func registerEach(ws ...worker.Worker) {
	for _, w := range ws {
		w.RegisterActivity(payments.Notify)
	}
}

func logAll(args ...interface{}) {}

func variadic(w worker.Worker) {
	w.RegisterActivity(payments.Notify)
	registerEach(w)
	logAll(w)
}

// methodHelper: a concrete method is followed like a function; an interface
// method can't be.
type wiring struct{}

func (wiring) register(w worker.Worker) { w.RegisterActivity(payments.Notify) }

type registrar interface{ Register(worker.Worker) }

func methodHelper(w worker.Worker, r registrar) {
	var wr wiring
	wr.register(w)
	r.Register(w)
	(wr.register)(w)                    // want `\(wr.register\): activity "Notify" \(registered at helpers/helpers.go:\d+\) is already registered`
	w.RegisterActivity(payments.Notify) // want `RegisterActivity: activity "Notify" is already registered`
}

// genericHelper: an instantiated generic helper resolves to its origin.
func genericHelper[T any](w worker.Worker, _ T) { w.RegisterWorkflow(payments.TransferWorkflow) }

func genericPair[K comparable, V any](w worker.Worker, _ K, _ V) {
	w.RegisterWorkflow(payments.RenewalWorkflow)
}

func callsGeneric(w worker.Worker) {
	genericHelper(w, 1)
	genericPair[int, string](w, 1, "x")
	genericPair(w, 1, "x")        // want `genericPair: workflow "RenewalWorkflow"`
	genericHelper[string](w, "x") // want `genericHelper\[string\]: workflow "TransferWorkflow" \(registered at helpers/helpers.go:\d+\) is already registered`
}

// paramPosition: only the parameter a helper registers on counts.
func paramPosition(c client.Client, other worker.Worker) {
	var w = worker.New(c, "payments", worker.Options{})
	lib.Pair(other, w)
	w.RegisterWorkflow(payments.TransferWorkflow)
	lib.Both(w, w)
	w.RegisterActivity(payments.Notify) // want `activity "Notify" is already registered on worker "w" by payments.Notify at lib/lib.go:\d+`
}

// literalCallee: a worker passed to a function literal is lost.
func literalCallee(w worker.Worker) {
	func(inner worker.Worker) { inner.RegisterActivity(payments.Notify) }(w)
	w.RegisterActivity(payments.Notify)
}
