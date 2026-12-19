package registration_test

import (
	"testing"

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
