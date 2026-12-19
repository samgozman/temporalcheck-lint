package heartbeat_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/samgozman/temporalcheck-lint/temporalcheck/heartbeat"
)

// Fixtures live in testdata/, a self-contained module (see testdata/go.mod), so
// the patterns below are module-relative package paths.

// TestFlagged: a HeartbeatTimeout set by an inline, local, package-level,
// parameterless-factory-returned, positional, named-constant or non-constant
// value, on an assigned or inline context, through a qualified, aliased or
// dot import, is reported for an activity that never heartbeats -- a function
// or method in this package or another, a method value on a typed nil pointer,
// a method expression, a generic instance, a cycle of methods, one that keeps
// its context local or calls a library without the SDK that dispatches only to
// what it owns -- naming where the timeout is set.
func TestFlagged(t *testing.T) {
	a := heartbeat.NewAnalyzer(heartbeat.Settings{Enabled: true})
	analysistest.Run(t, analysistest.TestData(), a, "heartbeatfixtures/flagged", "heartbeatfixtures/dotimport")
}

// TestBenign: activities that heartbeat (directly, through a helper, a
// goroutine, a callback, a value handed to an interface or a constrained type
// parameter, or in another package) or may (a call through an interface or
// func value that receives a context; a context sent, stored or put in a
// literal; an interface or func value handed to a library that calls it),
// options that don't set the timeout or can't be pinned to one literal (a
// factory with parameters or a receiver), contexts we can't track and targets
// we can't resolve are all silent.
func TestBenign(t *testing.T) {
	a := heartbeat.NewAnalyzer(heartbeat.Settings{Enabled: true})
	analysistest.Run(t, analysistest.TestData(), a, "heartbeatfixtures/benign")
}

// TestFacts: an exported function exports "heartbeats" when some path calls
// RecordHeartbeat and "may heartbeat" when it hands a context to an interface
// or func value, in a package that sees the SDK (which also exports a package
// fact) and in one that doesn't.
func TestFacts(t *testing.T) {
	a := heartbeat.NewAnalyzer(heartbeat.Settings{Enabled: true})
	analysistest.Run(t, analysistest.TestData(), a, "heartbeatfixtures/payments", "heartbeatfixtures/ledger")
}

// TestDefaultOff: the analyzer is opt-in; left unset it reports nothing and
// exports no facts.
func TestDefaultOff(t *testing.T) {
	a := heartbeat.NewAnalyzer(heartbeat.Settings{})
	analysistest.Run(t, analysistest.TestData(), a, "heartbeatfixtures/defaultoff")
}

// TestNolint: a //nolint:temporalcheck on the ExecuteActivity line silences
// that diagnostic only.
func TestNolint(t *testing.T) {
	a := heartbeat.NewAnalyzer(heartbeat.Settings{Enabled: true})
	analysistest.Run(t, analysistest.TestData(), a, "heartbeatfixtures/nolint")
}

// TestNolintFile: a directive before the package clause silences the file.
func TestNolintFile(t *testing.T) {
	a := heartbeat.NewAnalyzer(heartbeat.Settings{Enabled: true})
	analysistest.Run(t, analysistest.TestData(), a, "heartbeatfixtures/nolintfile")
}

// TestClosesFirst: a constant HeartbeatTimeout no shorter than a constant
// StartToCloseTimeout or ScheduleToCloseTimeout is silent; a shorter one, an
// unset or non-constant other timeout, or a non-constant HeartbeatTimeout is
// reported.
func TestClosesFirst(t *testing.T) {
	a := heartbeat.NewAnalyzer(heartbeat.Settings{Enabled: true})
	analysistest.Run(t, analysistest.TestData(), a, "heartbeatfixtures/closesfirst")
}

// TestOpaqueArgs: a value holding a func or an interface anywhere inside it,
// handed to a library that calls through such values, makes the activity "may
// heartbeat"; a value holding only data, contexts and errors does not.
func TestOpaqueArgs(t *testing.T) {
	a := heartbeat.NewAnalyzer(heartbeat.Settings{Enabled: true})
	analysistest.Run(t, analysistest.TestData(), a, "heartbeatfixtures/opaquearg")
}

// TestAsyncCompletion: an activity that returns activity.ErrResultPending or
// hands on its task token is heartbeated through the client, so it "may
// heartbeat".
func TestAsyncCompletion(t *testing.T) {
	a := heartbeat.NewAnalyzer(heartbeat.Settings{Enabled: true})
	analysistest.Run(t, analysistest.TestData(), a, "heartbeatfixtures/async")
}

// TestStdlibCalls: a standard-library callee that may call back is held
// against the caller only for a func or non-empty interface handed to it
// directly, not for the interfaces inside its own types.
func TestStdlibCalls(t *testing.T) {
	a := heartbeat.NewAnalyzer(heartbeat.Settings{Enabled: true})
	analysistest.Run(t, analysistest.TestData(), a, "heartbeatfixtures/stdcall")
}

// TestContextLike: an interface that embeds context.Context, or a struct that
// wraps one, counts as a context: handed to a func value or sent on a
// channel, it makes the activity "may heartbeat".
func TestContextLike(t *testing.T) {
	a := heartbeat.NewAnalyzer(heartbeat.Settings{Enabled: true})
	analysistest.Run(t, analysistest.TestData(), a, "heartbeatfixtures/ctxlike")
}

// TestParamTimeout: a HeartbeatTimeout read from a parameter or the receiver of
// the workflow building the options is silent; a constant beside one is not.
func TestParamTimeout(t *testing.T) {
	a := heartbeat.NewAnalyzer(heartbeat.Settings{Enabled: true})
	analysistest.Run(t, analysistest.TestData(), a, "heartbeatfixtures/paramtimeout")
}

// TestReconfigured: a context reconfigured later in a loop, or before a goto
// jumps back, has no one set of options at the call, so it is silent.
func TestReconfigured(t *testing.T) {
	a := heartbeat.NewAnalyzer(heartbeat.Settings{Enabled: true})
	analysistest.Run(t, analysistest.TestData(), a, "heartbeatfixtures/reconfigured")
}
