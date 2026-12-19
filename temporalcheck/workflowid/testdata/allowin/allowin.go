package allowin

import (
	"context"

	"github.com/google/uuid"
	"go.temporal.io/sdk/client"
)

func ReportWorkflow() {}

type Scheduler struct{ c client.Client }

type Batch[T any] struct{ c client.Client }

// Each run of a fan-out is new work, so a fresh ID is intended here: the
// AllowIn patterns silence these functions and methods.
func FanOutReports(ctx context.Context, c client.Client) {
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: uuid.NewString()}, ReportWorkflow)
}

func (s *Scheduler) Tick(ctx context.Context) {
	s.c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: uuid.NewString()}, ReportWorkflow)
}

func (b *Batch[T]) Run(ctx context.Context) {
	b.c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: uuid.NewString()}, ReportWorkflow)
}

// The patterns match the "Type.Method" form only, so the same method name on
// another type, and other functions, are still reported.
type Importer struct{ c client.Client }

func (i Importer) Tick(ctx context.Context) {
	i.c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: uuid.NewString()}, ReportWorkflow) // want `built from uuid\.NewString`
}

func StartReport(ctx context.Context, c client.Client) {
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: uuid.NewString()}, ReportWorkflow) // want `built from uuid\.NewString`
}
