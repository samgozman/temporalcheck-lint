// want package:"reaches the Temporal SDK"

// Package stdcall calls standard-library functions that may call back through
// interfaces. Only what an activity hands them directly as a func or a
// non-empty interface may carry its heartbeat; the interfaces inside the
// library's own types (an *http.Request's Body) and any-typed operands don't.
package stdcall

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"go.temporal.io/sdk/workflow"
)

type FetchActivities struct {
	handler slog.Handler
}

// Fetch only talks HTTP: nothing it hands the client can heartbeat.
func (a *FetchActivities) Fetch(ctx context.Context, url string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, "fetched", "url", url, "status", resp.StatusCode)
	return resp.Body.Close()
}

// Forward hands an injected handler to the library, which calls it.
func (a *FetchActivities) Forward(ctx context.Context) error { // want Forward:"may heartbeat"
	slog.NewLogLogger(a.handler, slog.LevelInfo).Print("forwarded")
	return nil
}

func fetch(ctx workflow.Context) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: time.Hour,
		HeartbeatTimeout:    time.Minute,
	})
	a := &FetchActivities{}
	workflow.ExecuteActivity(ctx, a.Fetch, "https://example.com") // want `activity "Fetch" never calls activity.RecordHeartbeat`
	workflow.ExecuteActivity(ctx, a.Forward)
	return nil
}
