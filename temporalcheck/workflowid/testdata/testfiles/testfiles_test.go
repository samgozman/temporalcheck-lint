package testfiles

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"go.temporal.io/sdk/client"
)

func TestReport(t *testing.T) {
	var c client.Client
	c.ExecuteWorkflow(context.Background(), client.StartWorkflowOptions{ID: uuid.NewString()}, ReportWorkflow)
}
