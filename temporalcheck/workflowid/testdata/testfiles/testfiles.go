package testfiles

import (
	"context"

	"github.com/google/uuid"
	"go.temporal.io/sdk/client"
)

func ReportWorkflow() {}

func StartReport(ctx context.Context, c client.Client) {
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: uuid.NewString()}, ReportWorkflow) // want `built from uuid\.NewString`
}
