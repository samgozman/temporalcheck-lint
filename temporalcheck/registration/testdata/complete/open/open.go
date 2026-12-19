// Package open has workers whose registrations aren't all in view, so a
// missing execution can't be told apart from one registered out of sight.
package open

import (
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"

	"registrationfixtures/renewals"
)

type holder struct{ w worker.Worker }

func dynamic(c client.Client, fn func()) {
	w := worker.New(c, "payments", worker.Options{})
	w.RegisterWorkflow(renewals.RenewalWorkflow)
	w.RegisterDynamicActivity(fn, activity.DynamicRegisterOptions{})
	w.RegisterDynamicWorkflow(fn, workflow.DynamicRegisterOptions{})
}

func escapes(c client.Client) *holder {
	w := worker.New(c, "payments", worker.Options{})
	w.RegisterWorkflow(renewals.RenewalWorkflow)
	return &holder{w: w}
}

func unknownHelper(c client.Client, setup func(worker.Worker)) {
	w := worker.New(c, "payments", worker.Options{})
	w.RegisterWorkflow(renewals.RenewalWorkflow)
	setup(w)
}

func opaqueTargets(c client.Client, acts interface{}, wf interface{}) {
	w := worker.New(c, "payments", worker.Options{})
	w.RegisterWorkflow(renewals.RenewalWorkflow)
	w.RegisterActivity(acts)
	w.RegisterWorkflow(wf)
}

// notOwned: a worker passed in may have registrations made by the caller.
func notOwned(w worker.Worker) {
	w.RegisterWorkflow(renewals.RenewalWorkflow)
}

// fromElsewhere: a worker not made by worker.New here.
func fromElsewhere(make func() worker.Worker) {
	w := make()
	w.RegisterWorkflow(renewals.RenewalWorkflow)
}

// copied: a worker copied from another variable isn't made here.
func copied(given worker.Worker) {
	w := given
	w.RegisterWorkflow(renewals.RenewalWorkflow)
}

// literal: a workflow given as a function literal executes nothing we read.
func literal(c client.Client) {
	w := worker.New(c, "payments", worker.Options{})
	w.RegisterWorkflow(func(ctx workflow.Context) error { return nil })
}
