// Package ledger never imports the SDK, so nothing in it can heartbeat except
// through code handed to it. Its calls through an interface or a func value
// still make a function "may heartbeat" when it is the activity itself, or
// when an activity hands it the value it calls; not when it dispatches to
// something it owns.
package ledger

import "context"

type Syncer interface {
	Sync(ctx context.Context) error
}

func Sync(ctx context.Context, s Syncer) error { // want Sync:"may heartbeat"
	return s.Sync(ctx)
}

// Default is configured by the program, never by an activity.
var Default Syncer

// Flush dispatches to its own Syncer; the cause is only recorded.
func Flush(ctx context.Context, cause error) error { // want Flush:"may heartbeat"
	return Default.Sync(ctx)
}

// Each runs a step it is handed.
func Each(ctx context.Context, step func(context.Context) error) error { // want Each:"may heartbeat"
	return step(ctx)
}

// RunAll calls Sync through its type parameter.
func RunAll[S Syncer](ctx context.Context, s S, n int) error { // want RunAll:"may heartbeat"
	for range n {
		if err := s.Sync(ctx); err != nil {
			return err
		}
	}
	return nil
}

func Post(ctx context.Context) error { return nil }

// Step is one stage of a batch its caller assembles.
type Step func(ctx context.Context) error

// Run runs the steps it is handed inside a slice.
func Run(ctx context.Context, steps []Step) error { // want Run:"may heartbeat"
	for _, step := range steps {
		if err := step(ctx); err != nil {
			return err
		}
	}
	return nil
}

// Record keeps v and syncs through the ledger's own Syncer.
func Record(ctx context.Context, v any) error { // want Record:"may heartbeat"
	return Default.Sync(ctx)
}

// Context is the context ledger code passes around: a context.Context that
// carries the tenant.
type Context interface {
	context.Context
	Tenant() string
}

type tenantContext struct {
	context.Context
	tenant string
}

func (c tenantContext) Tenant() string { return c.tenant }

// WithTenant puts ctx in a literal, so it may heartbeat; a caller is not held
// to that, ledger can't see the SDK.
func WithTenant(ctx context.Context, tenant string) Context { // want WithTenant:"may heartbeat"
	return tenantContext{ctx, tenant}
}

// Scope is a concrete type wrapping a context.
type Scope struct {
	context.Context
	Tenant string
}

func NewScope(ctx context.Context, tenant string) Scope { // want NewScope:"may heartbeat"
	return Scope{ctx, tenant}
}
