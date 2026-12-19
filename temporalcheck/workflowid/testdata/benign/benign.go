package benign

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/workflow"
)

type ChargeRequest struct {
	OrderID string
	Placed  time.Time
}

func (r ChargeRequest) Key() string { return r.OrderID }

func ChargeWorkflow(ctx workflow.Context, req ChargeRequest) error { return nil }

// IDs derived from the request deduplicate retries: never reported.
func derived(ctx context.Context, c client.Client, req ChargeRequest) {
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "charge-" + req.OrderID}, ChargeWorkflow, req)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: req.Key()}, ChargeWorkflow, req)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: fmt.Sprintf("charge-%s-%d", req.OrderID, req.Placed.Unix())}, ChargeWorkflow, req)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: uuid.Must(uuid.Parse(req.OrderID)).String()}, ChargeWorkflow, req)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: uuid.UUID.String(uuid.UUID{})}, ChargeWorkflow, req)
}

// A source outside the ID field, or behind a call we don't look into, is out
// of scope.
func elsewhere(ctx context.Context, c client.Client, req ChargeRequest) {
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID:        req.OrderID,
		TaskQueue: "charges-" + time.Now().Format("2006"),
	}, ChargeWorkflow, req, uuid.NewString())
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: strconv.Itoa(strings.Count(uuid.NewString(), "-"))}, ChargeWorkflow, req)
	g := gens{next: uuid.NewString}
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: g.next()}, ChargeWorkflow, req)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: newID()}, ChargeWorkflow, req)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: func() string { return uuid.NewString() }()}, ChargeWorkflow, req)
	gen := uuid.NewString
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: gen()}, ChargeWorkflow, req)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: fmt.Sprint(len(req.OrderID)) + time.Since(req.Placed).String()}, ChargeWorkflow, req)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: generic[string](req.OrderID)}, ChargeWorkflow, req)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: error.Error(fmt.Errorf("charge"))}, ChargeWorkflow, req)
	// Positional literals aren't read.
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{uuid.NewString(), "charges"}, ChargeWorkflow, req)
	var opts client.StartWorkflowOptions
	opts.TaskQueue = uuid.NewString()
	a, b := uuid.NewString(), req.OrderID
	opts.ID, opts.TaskQueue = b, a
	opts.ID, _ = split(req.OrderID)
	c.ExecuteWorkflow(ctx, opts, ChargeWorkflow, req)
}

// A coarse calendar field is a deliberate bucket: every retry within the year,
// or under the same zone, gets the same ID.
func buckets(ctx context.Context, c client.Client, req ChargeRequest) {
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: fmt.Sprintf("statement-%s-%d", req.OrderID, time.Now().Year())}, ChargeWorkflow, req)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "tz-" + time.Now().Location().String()}, ChargeWorkflow, req)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: fmt.Sprint(time.Time.Hour(time.Now()))}, ChargeWorkflow, req)
}

// workflow.Now is replay-safe and changes per parent run just like the SDK's
// default child ID, so a child ID built from it is no worse than leaving it
// empty.
func ParentWorkflow(ctx workflow.Context, req ChargeRequest) error {
	cctx := workflow.WithChildOptions(ctx, workflow.ChildWorkflowOptions{
		WorkflowID: "ledger-" + workflow.Now(ctx).Format("20060102"),
	})
	return workflow.ExecuteChildWorkflow(cctx, ChargeWorkflow, req).Get(cctx, nil)
}

type gens struct{ next func() string }

// A struct of another package that happens to have an ID field is not an
// options type.
type StartWorkflowOptions struct{ ID string }

type audit struct{ ID string }

func lookalikes() {
	_ = StartWorkflowOptions{ID: uuid.NewString()}
	a := audit{}
	a.ID = uuid.NewString()
	_ = map[string]string{"ID": uuid.NewString()}
	time.Local = time.UTC
}

func newID() string { return uuid.NewString() }

func generic[T any](v T) T { return v }

func split(s string) (string, string) { return s, s }
