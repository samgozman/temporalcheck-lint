// Package nolint exercises per-call //nolint suppression. A call carrying a
// directive that names the plugin (temporalcheck), names all, or is bare must
// report nothing; a directive naming only other linters must not suppress.
package nolint

import "go.temporal.io/sdk/workflow"

type Activities struct{}

func (a *Activities) Greet(name string) error { return nil }

func Workflow(ctx workflow.Context) error {
	var a *Activities

	// Bare //nolint suppresses every linter, including this one.
	_ = workflow.ExecuteActivity(ctx, a.Greet) //nolint

	// Names the plugin explicitly.
	_ = workflow.ExecuteActivity(ctx, a.Greet) //nolint:temporalcheck

	// In a list, with a trailing explanation.
	_ = workflow.ExecuteActivity(ctx, a.Greet, "x", "y") //nolint:gocritic,temporalcheck // intentional

	// //nolint:all suppresses too.
	_ = workflow.ExecuteActivity(ctx, a.Greet, "x", "y") //nolint:all

	// A directive on the call's opening line suppresses the arity diagnostic
	// reported there, even when the call spans lines.
	_ = workflow.ExecuteActivity( //nolint:temporalcheck
		ctx,
		a.Greet,
	)

	// Only other linters named: the execargs diagnostic still fires.
	_ = workflow.ExecuteActivity(ctx, a.Greet) //nolint:gocritic // want `ExecuteActivity: activity "Greet" expects 1 argument, got 0 \(arity\)`

	// Names the analyzer rather than the plugin: golangci-lint knows this linter
	// only as "temporalcheck", so this does not suppress.
	_ = workflow.ExecuteActivity(ctx, a.Greet) //nolint:execargs // want `ExecuteActivity: activity "Greet" expects 1 argument, got 0 \(arity\)`

	return nil
}

func (a *Activities) Transfer(id string, amount int64) error { return nil }

// A directive covers its own line only, as in golangci-lint: one written on an
// argument line or after the closing paren does not silence the call around it.
func MultiLine(ctx workflow.Context) error {
	var a *Activities

	_ = workflow.ExecuteActivity(ctx, // want `ExecuteActivity: activity "Greet" expects 1 argument, got 0 \(arity\)`
		a.Greet, //nolint:temporalcheck // meant for the target line only
	)

	_ = workflow.ExecuteActivity(ctx, // want `ExecuteActivity: activity "Greet" expects 1 argument, got 0 \(arity\)`
		a.Greet,
	) //nolint:temporalcheck

	// A directive on the opening line covers that line; an argument on a later
	// line is still checked.
	_ = workflow.ExecuteActivity(ctx, a.Transfer, //nolint:temporalcheck // the id is fine
		"id",
		"not-an-amount", // want `ExecuteActivity: arg 2 of "Transfer" has type (untyped )?string, want int64 \(strict-types\)`
	)

	// A directive on its own line above the statement covers all of it.
	//nolint:temporalcheck // legacy call, fixed separately
	_ = workflow.ExecuteActivity(ctx,
		a.Transfer,
		"id",
		"not-an-amount",
	)

	return nil
}
