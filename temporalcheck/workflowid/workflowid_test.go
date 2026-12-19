package workflowid_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/samgozman/temporalcheck-lint/temporalcheck/workflowid"
)

// Fixtures live in testdata/, a self-contained module (see testdata/go.mod), so
// the patterns below are module-relative package paths.

// TestFlagged: a StartWorkflowOptions.ID or ChildWorkflowOptions.WorkflowID
// built from uuid.New*, time.Now or workflow.Now -- directly, through a method,
// fmt/strconv formatting, a conversion or concatenation -- is reported at the
// value, in a keyed literal or a field assignment.
func TestFlagged(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), workflowid.NewAnalyzer(workflowid.Settings{Enabled: true}), "workflowidfixtures/flagged")
}

// TestLocals: a local assigned exactly once from a source is followed and named
// in the message; a parameter, a reassigned, address-taken, multi-value, range
// or package-level variable, and a function result are not.
func TestLocals(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), workflowid.NewAnalyzer(workflowid.Settings{Enabled: true}), "workflowidfixtures/locals")
}

// TestBenign: IDs derived from the request, sources outside the ID field or
// behind calls we don't look into, positional literals and look-alike structs
// are silent.
func TestBenign(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), workflowid.NewAnalyzer(workflowid.Settings{Enabled: true}), "workflowidfixtures/benign")
}

// TestAllowIn: a function or "Type.Method" matching an AllowIn pattern is
// silent; the same method name on another type is still reported.
func TestAllowIn(t *testing.T) {
	a := workflowid.NewAnalyzer(workflowid.Settings{Enabled: true, AllowIn: []string{`^FanOut`, `^Scheduler\.Tick$`, `^Batch\.Run$`}})
	analysistest.Run(t, analysistest.TestData(), a, "workflowidfixtures/allowin")
}

// TestDefaultOff: the analyzer is opt-in; without Enabled it reports nothing.
func TestDefaultOff(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), workflowid.NewAnalyzer(workflowid.Settings{}), "workflowidfixtures/disabled")
}

// TestTestFiles: a random ID in a _test.go file is skipped (tests want a fresh
// run each time), while the same code in a regular file of the package is
// still reported.
func TestTestFiles(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), workflowid.NewAnalyzer(workflowid.Settings{Enabled: true}), "workflowidfixtures/testfiles")
}

// TestNolint: a //nolint:temporalcheck on the value's line silences that
// diagnostic only.
func TestNolint(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), workflowid.NewAnalyzer(workflowid.Settings{Enabled: true}), "workflowidfixtures/nolint")
}

// TestNolintFile: a directive before the package clause silences the file.
func TestNolintFile(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), workflowid.NewAnalyzer(workflowid.Settings{Enabled: true}), "workflowidfixtures/nolintfile")
}
