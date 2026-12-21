package flagged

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

func RenewalWorkflow(ctx workflow.Context, accountID string) error { return nil }

func StartRenewal(ctx context.Context, c client.Client, accountID string) error {
	_, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID:        uuid.NewString(), // want `StartWorkflowOptions\.ID is built from uuid\.NewString, so a retried start never deduplicates; derive the ID from the request \(workflow-id\)`
		TaskQueue: "renewals",
	}, RenewalWorkflow, accountID)
	return err
}

// Every source, through every shape that keeps its value.
func shapes(accountID string) []client.StartWorkflowOptions {
	return []client.StartWorkflowOptions{
		{ID: uuid.New().String()},                                           // want `built from uuid\.New,`
		{ID: uuid.Must(uuid.NewRandom()).String()},                          // want `built from uuid\.NewRandom,`
		{ID: uuid.Must(uuid.NewV7()).String()},                              // want `built from uuid\.NewV7,`
		{ID: uuid.Must(uuid.NewUUID()).String()},                            // want `built from uuid\.NewUUID,`
		{ID: uuid.Must(uuid.NewV6()).String()},                              // want `built from uuid\.NewV6,`
		{ID: "renewal-" + uuid.NewString()},                                 // want `built from uuid\.NewString,`
		{ID: accountID + "-" + (time.Now().Format(time.RFC3339))},           // want `built from time\.Now,`
		{ID: fmt.Sprintf("renewal-%s-%d", accountID, time.Now().Unix())},    // want `built from time\.Now,`
		{ID: fmt.Sprint("renewal-", uuid.New())},                            // want `built from uuid\.New,`
		{ID: strconv.FormatInt(time.Now().UTC().UnixNano(), 10)},            // want `built from time\.Now,`
		{ID: strconv.FormatInt(int64(time.Now().Unix()), 10)},               // want `built from time\.Now,`
		{ID: uuid.UUID.String(uuid.New())},                                  // want `built from uuid\.New,`
		{ID: string(fmt.Appendf(nil, "renewal-%d", time.Now().UnixNano()))}, // want `built from time\.Now,`
		{ID: strings.ToUpper(uuid.NewString())},                             // want `built from uuid\.NewString,`
		{ID: strings.Join([]string{accountID, uuid.NewString()}, "-")},      // want `built from uuid\.NewString,`
		{ID: strings.ReplaceAll("renewal-{id}", "{id}", uuid.NewString())},  // want `built from uuid\.NewString,`
		{ID: fmt.Sprint(map[string]string{"renewal": uuid.NewString()})},    // want `built from uuid\.NewString,`
	}
}

// A layout or rounding finer than the hour, or one that isn't constant, still
// varies between retries.
func fineBuckets(accountID, layout string, d time.Duration) []client.StartWorkflowOptions {
	return []client.StartWorkflowOptions{
		{ID: "renewal-" + time.Now().Format("2006-01-02T15:04")},                // want `built from time\.Now,`
		{ID: "renewal-" + time.Now().Format("2006-01-02 15:04:05")},             // want `built from time\.Now,`
		{ID: "renewal-" + time.Now().Format("20060102.000")},                    // want `built from time\.Now,`
		{ID: "renewal-" + time.Now().Format(time.Kitchen)},                      // want `built from time\.Now,`
		{ID: "renewal-" + time.Now().Format("v4-2006")},                         // want `built from time\.Now,`
		{ID: "renewal-" + time.Now().Format(layout)},                            // want `built from time\.Now,`
		{ID: string(time.Now().AppendFormat(nil, time.RFC3339))},                // want `built from time\.Now,`
		{ID: string(time.Now().AppendFormat([]byte(uuid.NewString()), "2006"))}, // want `built from uuid\.NewString,`
		{ID: time.Now().Truncate(time.Minute).Format(time.RFC3339)},             // want `built from time\.Now,`
		{ID: time.Now().Round(59 * time.Minute).Format(time.RFC3339)},           // want `built from time\.Now,`
		{ID: time.Now().Truncate(d).Format(time.RFC3339)},                       // want `built from time\.Now,`
		{ID: time.Time.Format(time.Now(), time.RFC3339)},                        // want `built from time\.Now,`
		{ID: accountID + uuid.Must(uuid.NewRandom()).String()},                  // want `built from uuid\.NewRandom,`
	}
}

// An options type reached through embedding or a type defined from it.
type renewalOpts struct {
	client.StartWorkflowOptions
	Note string
}

type sharedOpts struct{ *client.StartWorkflowOptions }

type startOpts client.StartWorkflowOptions

type childOpts workflow.ChildWorkflowOptions

func wrapped() {
	var o renewalOpts
	o.ID = uuid.NewString() // want `StartWorkflowOptions\.ID is built from uuid\.NewString`
	var p sharedOpts
	p.ID = uuid.NewString()                     // want `StartWorkflowOptions\.ID is built from uuid\.NewString`
	_ = startOpts{ID: uuid.NewString()}         // want `StartWorkflowOptions\.ID is built from uuid\.NewString`
	_ = childOpts{WorkflowID: uuid.NewString()} // want `ChildWorkflowOptions\.WorkflowID is built from uuid\.NewString`
	_ = o
}

// An assignment to the field, through a value or a pointer.
func assigned(opts *client.StartWorkflowOptions) {
	var o client.StartWorkflowOptions
	o.ID = uuid.NewString()                    // want `StartWorkflowOptions\.ID is built from uuid\.NewString`
	opts.ID = "renewal-" + time.Now().String() // want `StartWorkflowOptions\.ID is built from time\.Now`
	opts.ID += uuid.NewString()                // want `StartWorkflowOptions\.ID is built from uuid\.NewString`
	_ = o
}

func ChildWorkflow(ctx workflow.Context) error { return nil }

func ParentWorkflow(ctx workflow.Context, orderID string) error {
	cctx := workflow.WithChildOptions(ctx, workflow.ChildWorkflowOptions{
		WorkflowID: "ledger-" + time.Now().Format("20060102"), // want `ChildWorkflowOptions\.WorkflowID is built from time\.Now, so it differs when the parent replays and the worker fails with a non-determinism error; derive the ID from the workflow input, or leave it empty for the SDK default \(workflow-id\)`
	})
	// A calendar bucket is no excuse in a child ID: a later replay builds another.
	_ = workflow.ChildWorkflowOptions{WorkflowID: fmt.Sprintf("audit-%s-%d", orderID, time.Now().Hour())} // want `ChildWorkflowOptions\.WorkflowID is built from time\.Now,`
	// A child ID gets no bucket pass: any wall-clock value can differ on replay.
	_ = workflow.ChildWorkflowOptions{WorkflowID: time.Now().Truncate(24 * time.Hour).Format(time.DateOnly)} // want `ChildWorkflowOptions\.WorkflowID is built from time\.Now,`
	cwo := &workflow.ChildWorkflowOptions{TaskQueue: "ledger"}
	cwo.WorkflowID = uuid.NewString() // want `ChildWorkflowOptions\.WorkflowID is built from uuid\.NewString`
	return workflow.ExecuteChildWorkflow(cctx, ChildWorkflow).Get(cctx, nil)
}

// A package-level literal is checked too.
var defaultOpts = client.StartWorkflowOptions{ID: uuid.NewString()} // want `built from uuid\.NewString`
