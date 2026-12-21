// Package nolint pins that the analyzers report straight through //nolint
// directives. golangci-lint's nolint processor filters temporalcheck
// diagnostics by the plugin name; an analyzer that dropped them itself would
// hide them from golangci-lint, and nolintlint would then report every
// directive as unused (and --fix would delete it).
package nolint

import "go.temporal.io/sdk/workflow"

func Workflow(ctx workflow.Context) error {
	var result string

	f := workflow.ExecuteActivity(ctx, "Activity")

	f.Get(ctx, &result) //nolint // want `Get: the returned error from Future\.Get is discarded`
	f.Get(ctx, &result) //nolint:temporalcheck // discarded on purpose // want `Get: the returned error from Future\.Get is discarded`

	//nolint:temporalcheck // covers the statement below
	f.Get(ctx, &result) // want `Get: the returned error from Future\.Get is discarded`

	return nil
}
