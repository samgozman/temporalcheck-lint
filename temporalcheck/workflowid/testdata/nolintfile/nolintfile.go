//nolint:temporalcheck // load-test driver: every start is new work
package nolintfile

import (
	"context"

	"github.com/google/uuid"
	"go.temporal.io/sdk/client"
)

func ReportWorkflow() {}

func StartReports(ctx context.Context, c client.Client) {
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: uuid.NewString()}, ReportWorkflow)
}
