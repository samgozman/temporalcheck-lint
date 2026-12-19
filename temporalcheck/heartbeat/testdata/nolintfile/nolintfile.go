// want package:"reaches the Temporal SDK"

//nolint:temporalcheck // whole-file suppression: directive before the package clause

// Package nolintfile proves a //nolint directive before the package clause
// suppresses every diagnostic in the file.
package nolintfile

import (
	"context"
	"time"

	"go.temporal.io/sdk/workflow"
)

func charge(ctx context.Context) error { return nil }

func payment(ctx workflow.Context) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{HeartbeatTimeout: time.Minute})
	return workflow.ExecuteActivity(ctx, charge).Get(ctx, nil)
}
