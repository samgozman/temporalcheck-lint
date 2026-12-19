package registration_test

import (
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/samgozman/temporalcheck-lint/temporalcheck/registration"
)

// Fixtures live in testdata/, a self-contained module (see testdata/go.mod), so
// the patterns below are module-relative package paths.

// TestDuplicate: every way of registering one name twice on a worker that the
// SDK panics on -- the same target, two receivers sharing a method name, a
// struct overlapping one of its methods, a promoted method, a shared
// RegisterOptions.Name or struct prefix -- is reported at the second call.
func TestDuplicate(t *testing.T) {
	a := registration.NewAnalyzer(registration.Settings{})
	analysistest.Run(t, analysistest.TestData(), a, "registrationfixtures/duplicate")
}

// TestBenign: registrations that never collide (distinct names, separate
// workers or registries, sibling branches, a disabled check, a renaming Name)
// and those we can't resolve (func values, opaque options, a reassigned or
// field-held worker) are silent.
func TestBenign(t *testing.T) {
	a := registration.NewAnalyzer(registration.Settings{})
	analysistest.Run(t, analysistest.TestData(), a, "registrationfixtures/benign")
}

// TestHelpers: registrations made by a helper the worker is passed to, in the
// same package or another (carried as a fact), count against the caller's
// worker; a duplicate inside one helper is reported there only once.
func TestHelpers(t *testing.T) {
	a := registration.NewAnalyzer(registration.Settings{})
	analysistest.Run(t, analysistest.TestData(), a, "registrationfixtures/helpers", "registrationfixtures/helpers/lib")
}

// TestDisabled: the Disabled setting turns the analyzer off.
func TestDisabled(t *testing.T) {
	a := registration.NewAnalyzer(registration.Settings{Disabled: true})
	analysistest.Run(t, analysistest.TestData(), a, "registrationfixtures/disabled")
}

// TestNolint: a //nolint:temporalcheck on the second registration's line
// silences that diagnostic only.
func TestNolint(t *testing.T) {
	a := registration.NewAnalyzer(registration.Settings{})
	analysistest.Run(t, analysistest.TestData(), a, "registrationfixtures/nolint")
}

// TestNolintFile: a directive before the package clause silences the file.
func TestNolintFile(t *testing.T) {
	a := registration.NewAnalyzer(registration.Settings{})
	analysistest.Run(t, analysistest.TestData(), a, "registrationfixtures/nolintfile")
}

// complete runs the analyzer with the opt-in completeness check on.
func complete() *analysis.Analyzer {
	return registration.NewAnalyzer(registration.Settings{RequireComplete: true})
}

// TestExecFacts: an exported function exports what it executes -- directly,
// through same-package helpers (recursion included) and through a helper in
// another package -- leaving out what can't be named (a func value, a string
// variable), local activities given by function, and executions routed to
// another task queue inline.
func TestExecFacts(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), complete(), "registrationfixtures/renewals", "registrationfixtures/renewals/steps")
}

// TestCompleteMissing: a workflow registered on a worker that never registers
// an activity or child workflow it executes is reported at its registration,
// naming the missing target and where it is executed. When a sibling of the
// missing target is already registered through a value, the fix registers it
// the same way, once per name.
func TestCompleteMissing(t *testing.T) {
	analysistest.RunWithSuggestedFixes(t, analysistest.TestData(), complete(), "registrationfixtures/complete/missing")
}

// TestCompleteCovered: struct registration, a shared method name, and a
// function registered under another Name all satisfy the SDK's lookup.
func TestCompleteCovered(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), complete(), "registrationfixtures/complete/covered")
}

// TestCompleteOpen: a worker whose registrations aren't all in view -- a
// dynamic registration, an escaping or unowned worker, an unknown helper, an
// unresolvable target -- is never reported for the kind we can't see.
func TestCompleteOpen(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), complete(), "registrationfixtures/complete/open")
}

// TestCompleteQueue: in a package that sets a TaskQueue on activity options,
// an activity whose options aren't in view may run on another worker and is
// skipped, while one with an inline literal and no TaskQueue is still checked.
func TestCompleteQueue(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), complete(), "registrationfixtures/complete/queue", "registrationfixtures/complete/queue/flows")
}

// TestCompleteViaHelper: a workflow registered by a helper in another package
// carries what it executes in the helper's fact.
func TestCompleteViaHelper(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), complete(), "registrationfixtures/complete/viahelper", "registrationfixtures/complete/viahelper/setup")
}

// TestCompleteNolint: a //nolint:temporalcheck on the registration line
// silences its completeness diagnostics.
func TestCompleteNolint(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), complete(), "registrationfixtures/complete/nolint")
}

// TestCompleteOff: with RequireComplete off (the default) nothing about
// completeness is reported or exported.
func TestCompleteOff(t *testing.T) {
	a := registration.NewAnalyzer(registration.Settings{})
	analysistest.Run(t, analysistest.TestData(), a, "registrationfixtures/complete/covered")
}

// TestCompleteRoutedHelper: a workflow package that sets a TaskQueue hands its
// context to a helper in another package. The helper's executions of that kind
// may run on another worker and are not held against this one, even under
// inline options that set no queue (the SDK keeps the context's); executions
// of a kind the caller doesn't route still are.
func TestCompleteRoutedHelper(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), complete(), "registrationfixtures/complete/routed", "registrationfixtures/complete/routed/flows", "registrationfixtures/complete/routed/steps")
}

// TestCompleteQueueHelpers: workflow.WithTaskQueue, WithWorkflowTaskQueue and
// a child's Namespace route like a TaskQueue in the options, inline or not.
func TestCompleteQueueHelpers(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), complete(), "registrationfixtures/complete/tqhelper", "registrationfixtures/complete/tqhelper/inline", "registrationfixtures/complete/tqhelper/actroute", "registrationfixtures/complete/tqhelper/childroute", "registrationfixtures/complete/tqhelper/nsroute")
}
