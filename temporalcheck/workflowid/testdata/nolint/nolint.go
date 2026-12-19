package nolint

import (
	"context"

	"github.com/google/uuid"
	"go.temporal.io/sdk/client"
)

func ReportWorkflow() {}

func StartReports(ctx context.Context, c client.Client) {
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: uuid.NewString()}, ReportWorkflow) //nolint:temporalcheck // one run per tick on purpose
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: uuid.NewString()}, ReportWorkflow) // want `built from uuid\.NewString`
}
