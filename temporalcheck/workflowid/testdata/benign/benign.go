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

// A date-only or hour layout, or a time truncated or rounded to an hour or
// more, dedupes every start in that hour or day on purpose.
func dateBuckets(ctx context.Context, c client.Client, req ChargeRequest) {
	const reportLayout = "2006-01-02"
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "report-" + time.Now().Format("2006-01-02")}, ChargeWorkflow, req)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "report-" + time.Now().UTC().Format(time.DateOnly)}, ChargeWorkflow, req)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "report-" + time.Now().Format(reportLayout)}, ChargeWorkflow, req)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "report-" + time.Now().Format("2006010215 MST")}, ChargeWorkflow, req)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "report-" + time.Now().Format("Jan 2, 2006 3PM")}, ChargeWorkflow, req)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "report-" + time.Time.Format(time.Now(), "2006-01")}, ChargeWorkflow, req)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: string(time.Now().AppendFormat([]byte("report-"), "2006-01-02"))}, ChargeWorkflow, req)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: time.Now().Truncate(24 * time.Hour).Format(time.RFC3339)}, ChargeWorkflow, req)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: fmt.Sprint(time.Now().Truncate(time.Hour).Unix())}, ChargeWorkflow, req)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: time.Now().Round(time.Hour).String()}, ChargeWorkflow, req)
	day := time.Now().Truncate(24 * time.Hour)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "report-" + day.Format(time.RFC3339)}, ChargeWorkflow, req)
	// A helper's result is not followed, so a start-of-day helper is fine.
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "report-" + startOfDay(time.Now()).Format(time.RFC3339)}, ChargeWorkflow, req)
	now := time.Now()
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "report-" + time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).Format(time.RFC3339)}, ChargeWorkflow, req)
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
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
