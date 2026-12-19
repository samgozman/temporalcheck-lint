// Package benign registers on workers in ways that never panic, or that the
// analyzer can't resolve and so leaves alone.
package benign

import (
	"context"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"

	"registrationfixtures/payments"
)

func distinct(c client.Client) {
	acts := &payments.TransferActivities{}
	w := worker.New(c, "payments", worker.Options{})
	w.RegisterActivity(acts.Charge)
	w.RegisterActivity(acts.Refund)
	w.RegisterWorkflow(payments.RenewalWorkflow)
	// An activity and a workflow live in separate registries.
	w.RegisterActivityWithOptions(payments.Notify, activity.RegisterOptions{Name: "RenewalWorkflow"})
}

// twoWorkers: each worker has its own registry.
func twoWorkers(c client.Client) {
	first := worker.New(c, "payments", worker.Options{})
	second := worker.New(c, "ledger", worker.Options{})
	first.RegisterActivity(payments.Notify)
	second.RegisterActivity(payments.Notify)
}

// branches: only one arm runs.
func branches(w worker.Worker, legacy bool, mode int) {
	if legacy {
		w.RegisterActivity(payments.Notify)
	} else {
		w.RegisterActivity(payments.Notify)
	}
	switch mode {
	case 1:
		w.RegisterWorkflow(payments.RenewalWorkflow)
	case 2:
		w.RegisterWorkflow(payments.RenewalWorkflow)
	}
}

// loopThenAfter: the first call is in a loop body that may not run.
func loopThenAfter(w worker.Worker, n int) {
	for i := 0; i < n; i++ {
		w.RegisterActivity(payments.Notify)
	}
	w.RegisterActivity(payments.Notify)
}

// disabledCheck: DisableAlreadyRegisteredCheck makes the second call a no-op.
func disabledCheck(w worker.Worker) {
	w.RegisterActivity(payments.Notify)
	w.RegisterActivityWithOptions(payments.Notify, activity.RegisterOptions{DisableAlreadyRegisteredCheck: true})
	w.RegisterWorkflow(payments.RenewalWorkflow)
	w.RegisterWorkflowWithOptions(payments.RenewalWorkflow, workflow.RegisterOptions{DisableAlreadyRegisteredCheck: true})
}

// prefixedStruct: the prefix renames every struct method, so the method value
// registered on its own does not collide.
func prefixedStruct(w worker.Worker) {
	acts := &payments.TransferActivities{}
	w.RegisterActivityWithOptions(acts, activity.RegisterOptions{Name: "pay."})
	w.RegisterActivity(acts.Charge)
}

// aliasedName: a Name replaces the function's name in the registry.
func aliasedName(w worker.Worker) {
	w.RegisterActivityWithOptions(payments.Notify, activity.RegisterOptions{Name: "notify-v2"})
	w.RegisterActivity(payments.Notify)
}

// literals: each function literal gets its own compiler-generated name.
func literals(w worker.Worker) {
	w.RegisterActivity(func(ctx context.Context) error { return nil })
	w.RegisterActivity(func(ctx context.Context) error { return nil })
}

// unresolved targets and options are skipped, never guessed.
func unresolved(w worker.Worker, fn func(context.Context) error, opts activity.RegisterOptions, acts interface{}, name string) {
	w.RegisterActivity(fn)
	w.RegisterActivity(fn)
	w.RegisterActivityWithOptions(payments.Notify, opts)
	w.RegisterActivityWithOptions(payments.Notify, opts)
	w.RegisterActivity(acts)
	w.RegisterActivity(acts)
	w.RegisterActivityWithOptions(payments.Notify, activity.RegisterOptions{Name: name})
	w.RegisterActivityWithOptions(payments.Notify, activity.RegisterOptions{Name: name})
	w.RegisterActivityWithOptions(payments.Notify, activity.RegisterOptions{"x", false, false})
	w.RegisterActivityWithOptions(payments.Notify, activity.RegisterOptions{"x", false, false})
	w.RegisterDynamicActivity(payments.Notify, activity.DynamicRegisterOptions{})
	w.RegisterDynamicActivity(payments.Notify, activity.DynamicRegisterOptions{})
}

// unknownCheck: a DisableAlreadyRegisteredCheck we can't evaluate may be true.
func unknownCheck(w worker.Worker, skip bool) {
	w.RegisterActivity(payments.Notify)
	w.RegisterActivityWithOptions(payments.Notify, activity.RegisterOptions{DisableAlreadyRegisteredCheck: skip})
}

// reassigned: one variable holds two workers in turn, so the analyzer can't
// tell their registrations apart.
func reassigned(c client.Client) {
	w := worker.New(c, "payments", worker.Options{})
	w.RegisterActivity(payments.Notify)
	w = worker.New(c, "ledger", worker.Options{})
	w.RegisterActivity(payments.Notify)
}

// perIteration: a worker declared in a loop is a fresh worker each time.
func perIteration(c client.Client, queues []string) {
	for _, q := range queues {
		w := worker.New(c, q, worker.Options{})
		w.RegisterActivity(payments.Notify)
	}
}

// fieldWorker: a worker held in a struct field isn't tracked.
type server struct{ w worker.Worker }

func (s *server) register() {
	s.w.RegisterActivity(payments.Notify)
	s.w.RegisterActivity(payments.Notify)
}

// invalidMethods: methods the SDK won't register as activities are not names.
func invalidMethods(w worker.Worker) {
	acts := &payments.TransferActivities{}
	w.RegisterActivityWithOptions(acts, activity.RegisterOptions{SkipInvalidStructFunctions: true})
	w.RegisterActivityWithOptions(acts.NotAnActivity, activity.RegisterOptions{Name: "NotAnActivityX"})
	w.RegisterActivityWithOptions(acts.TooManyResults, activity.RegisterOptions{Name: "TooManyResultsX"})
}

// notAPointer: a struct value isn't a valid target, so it registers nothing.
func notAPointer(w worker.Worker) {
	w.RegisterActivity(payments.TransferActivities{})
	w.RegisterActivity(payments.TransferActivities{})
	w.RegisterWorkflow(&payments.TransferActivities{})
	w.RegisterWorkflow(&payments.TransferActivities{})
}

// notAWorker: a Register-named method of another type is not the SDK's.
type fakeRegistry struct{}

func (fakeRegistry) RegisterActivity(a interface{}) {}

func notAWorker(r fakeRegistry) {
	r.RegisterActivity(payments.Notify)
	r.RegisterActivity(payments.Notify)
}

// declaredThenAssigned: a bare declaration plus one assignment is one worker.
func declaredThenAssigned(c client.Client) {
	var w worker.Worker
	var unrelated = 1
	_ = unrelated
	w = worker.New(c, "payments", worker.Options{})
	w.RegisterActivity(payments.Notify)
}

// funcField: a func-typed field's value is unknown.
type config struct{ run func(context.Context) error }

func funcField(w worker.Worker, cfg config) {
	w.RegisterActivity(cfg.run)
	w.RegisterActivity(cfg.run)
}

// pointerToNonStruct: a pointer to a named non-struct type isn't a struct
// registration.
type counter int

func (*counter) Increment(ctx context.Context) error { return nil }

func pointerToNonStruct(w worker.Worker) {
	c := new(counter)
	w.RegisterActivity(c)
	w.RegisterActivity(c)
}

// packageWorker: a registration in a package-level initializer has no block to
// enclose a later one.
var pkgWorker worker.Worker

var _ = registerNotify(pkgWorker)

func registerNotify(w worker.ActivityRegistry) bool {
	w.RegisterActivity(payments.Notify)
	return true
}

func registerPackageWorker() {
	pkgWorker.RegisterActivity(payments.Notify)
}

// RenewalJobs keeps a workflow next to its activities. The SDK rejects a
// workflow.Context method as an activity (and skips it under
// SkipInvalidStructFunctions), so Process is not an activity name here.
type RenewalJobs struct{}

func (*RenewalJobs) Process(ctx workflow.Context) error { return nil }

func (*RenewalJobs) Notify(ctx context.Context) error { return nil }

// LedgerJobs has an activity named like RenewalJobs' workflow.
type LedgerJobs struct{}

func (*LedgerJobs) Process(ctx context.Context) error { return nil }

// workflowOnStruct: the workflow method on RenewalJobs never takes the
// activity name Process, so LedgerJobs may.
func workflowOnStruct(w worker.Worker) {
	jobs := &RenewalJobs{}
	w.RegisterActivityWithOptions(jobs, activity.RegisterOptions{SkipInvalidStructFunctions: true})
	w.RegisterWorkflow(jobs.Process)
	w.RegisterActivity(&LedgerJobs{})
}
