package locals

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.temporal.io/sdk/client"
)

func TransferWorkflow() {}

// A local assigned exactly once from a source is followed, through chains of
// such locals; the message names the variable the field reads.
func followed(ctx context.Context, c client.Client) {
	id := uuid.NewString()
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: id}, TransferWorkflow) // want `StartWorkflowOptions\.ID is built from uuid\.NewString \(through id\), so`

	raw := uuid.New()
	key := fmt.Sprintf("transfer-%s", raw)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: key}, TransferWorkflow) // want `built from uuid\.New \(through key\)`

	var declared = "transfer-" + uuid.NewString()
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: declared}, TransferWorkflow) // want `built from uuid\.NewString \(through declared\)`

	var later string
	later = uuid.NewString()
	opts := client.StartWorkflowOptions{}
	opts.ID = later // want `built from uuid\.NewString \(through later\)`
	c.ExecuteWorkflow(ctx, opts, TransferWorkflow)

	// The value of a two-value constructor is followed; its error is not.
	random, err := uuid.NewRandom()
	if err != nil {
		return
	}
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: random.String()}, TransferWorkflow) // want `built from uuid\.NewRandom \(through random\)`
	var v7, _ = uuid.NewV7()
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "transfer-" + v7.String()}, TransferWorkflow) // want `built from uuid\.NewV7 \(through v7\)`

	// A value-receiver method leaves the local as it was.
	now := time.Now()
	_ = now.Unix()
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: now.String()}, TransferWorkflow) // want `built from time\.Now \(through now\)`
}

// A local in a package-level function literal is followed too.
var Starter = func() client.StartWorkflowOptions {
	id := uuid.NewString()
	return client.StartWorkflowOptions{ID: id} // want `built from uuid\.NewString \(through id\)`
}

// Anything but a single one-to-one assignment in this function is out of scope.
func notFollowed(ctx context.Context, c client.Client, param string, retry bool, body []byte) {
	twice := param
	if retry {
		twice = uuid.NewString()
	}
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: twice}, TransferWorkflow)

	var addressed string
	fill(&addressed)
	addressed = uuid.NewString()
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: addressed}, TransferWorkflow)

	ok, multi := lookup()
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: multi}, TransferWorkflow)
	_ = ok

	// A pointer-receiver method may overwrite the local (here from the body).
	decoded := time.Now()
	_ = decoded.UnmarshalJSON(body)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "at-" + decoded.Format(time.RFC3339)}, TransferWorkflow)
	read := time.Now
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: read().String()}, TransferWorkflow)

	var a, b = pair()
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: a + b}, TransferWorkflow)

	bumped := 0
	bumped++
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: fmt.Sprint(bumped)}, TransferWorkflow)

	ranged := ""
	for _, ranged = range []string{uuid.NewString()} {
	}
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: ranged}, TransferWorkflow)
	for k := range map[string]int{} {
		c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: k}, TransferWorkflow)
	}

	appended := "transfer-"
	appended += uuid.NewString()
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: appended}, TransferWorkflow)

	var zero string
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: zero + param}, TransferWorkflow)

	// A cycle between locals ends the search instead of looping.
	var x, y string
	x = y
	y = x
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: x}, TransferWorkflow)

	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: pkgID}, TransferWorkflow)
	c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: newID()}, TransferWorkflow)
}

var pkgID = uuid.NewString()

func newID() string { return uuid.NewString() }

func fill(s *string) {}

func pair() (string, string) { return "", "" }

func lookup() (bool, string) { return false, "" }
