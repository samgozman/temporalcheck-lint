// want package:"reaches the Temporal SDK"

// Package benign holds look-alikes that must not be reported: activities that
// heartbeat or may, options that leave HeartbeatTimeout unset or can't be
// pinned to one literal, contexts we can't track, and targets we can't resolve.
package benign

import (
	"context"
	"io"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/workflow"

	"heartbeatfixtures/ledger"
	"heartbeatfixtures/payments"
)

// UploadActivities heartbeat in every way an activity can reach RecordHeartbeat.
type UploadActivities struct {
	progress *progressReader
	store    payments.Store
	hook     func(context.Context) error
}

func (a *UploadActivities) Direct(ctx context.Context) error { // want Direct:"heartbeats"
	activity.RecordHeartbeat(ctx)
	return nil
}

func (a *UploadActivities) ViaHelper(ctx context.Context) error { return a.ping(ctx) } // want ViaHelper:"heartbeats"

func (a *UploadActivities) ping(ctx context.Context) error {
	activity.RecordHeartbeat(ctx, "ping")
	return nil
}

// InGoroutine heartbeats from a ticker goroutine, the usual long-run shape.
func (a *UploadActivities) InGoroutine(ctx context.Context) error { // want InGoroutine:"heartbeats"
	done := make(chan struct{})
	defer close(done)
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				activity.RecordHeartbeat(ctx)
			}
		}
	}()
	return nil
}

// Cycle reaches a heartbeat through a recursive pair of helpers.
func (a *UploadActivities) Cycle(ctx context.Context) error { return even(ctx, 4) } // want Cycle:"heartbeats"

func even(ctx context.Context, n int) error {
	if n == 0 {
		return nil
	}
	return odd(ctx, n-1)
}

func odd(ctx context.Context, n int) error {
	activity.RecordHeartbeat(ctx)
	return even(ctx, n)
}

// Callback hands a heartbeating method to a helper that calls it.
func (a *UploadActivities) Callback(ctx context.Context) error { // want Callback:"heartbeats"
	return retry(ctx, a.ViaHelper)
}

func retry(ctx context.Context, step func(context.Context) error) error { return step(ctx) }

// progressReader heartbeats as it is read.
type progressReader struct {
	ctx context.Context
	r   io.Reader
}

func (p *progressReader) Read(b []byte) (int, error) { // want Read:"heartbeats"
	activity.RecordHeartbeat(p.ctx)
	return p.r.Read(b)
}

// Handed passes a reader built elsewhere to io.Copy, which reads from it.
func (a *UploadActivities) Handed(ctx context.Context, dst io.Writer) error { // want Handed:"heartbeats"
	_, err := io.Copy(dst, a.progress)
	return err
}

// Built makes a reader and hands it on through an interface variable.
func (a *UploadActivities) Built(ctx context.Context, src io.Reader) error { // want Built:"heartbeats"
	var r io.Reader = &progressReader{ctx: ctx, r: src}
	_, err := io.ReadAll(r)
	return err
}

// The ones below may heartbeat through a call we can't follow.

func (a *UploadActivities) ViaInterface(ctx context.Context) error { return a.store.Save(ctx) } // want ViaInterface:"may heartbeat"

func (a *UploadActivities) ViaFuncField(ctx context.Context) error { return a.hook(ctx) } // want ViaFuncField:"may heartbeat"

func (a *UploadActivities) ViaOtherPackage(ctx context.Context) error { // want ViaOtherPackage:"may heartbeat"
	return payments.Watch(ctx, func(context.Context) error { return nil })
}

func run[F func(context.Context) error](ctx context.Context, f F) error { return f(ctx) }

func (a *UploadActivities) ViaTypeParam(ctx context.Context) error { // want ViaTypeParam:"may heartbeat"
	return run(ctx, func(context.Context) error { return nil })
}

// Activities refers to heartbeating methods, so it carries the fact too: a
// function handed to something may be called by it.
func Activities(ctx workflow.Context, uploads *UploadActivities) error { // want Activities:"heartbeats"
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{HeartbeatTimeout: time.Minute})
	workflow.ExecuteActivity(ctx, uploads.Direct)
	workflow.ExecuteActivity(ctx, uploads.ViaHelper)
	workflow.ExecuteActivity(ctx, uploads.InGoroutine)
	workflow.ExecuteActivity(ctx, uploads.Cycle)
	workflow.ExecuteActivity(ctx, uploads.Callback)
	workflow.ExecuteActivity(ctx, uploads.Handed)
	workflow.ExecuteActivity(ctx, uploads.Built)
	workflow.ExecuteActivity(ctx, uploads.ViaInterface)
	workflow.ExecuteActivity(ctx, uploads.ViaFuncField)
	workflow.ExecuteActivity(ctx, uploads.ViaOtherPackage)
	workflow.ExecuteActivity(ctx, uploads.ViaTypeParam)
	workflow.ExecuteActivity(ctx, payments.Upload)
	workflow.ExecuteActivity(ctx, payments.Poll)
	var transfers *payments.TransferActivities
	workflow.ExecuteActivity(ctx, transfers.Settle)
	// The activity itself is the call through an interface, even in a package
	// that can't see the SDK.
	workflow.ExecuteActivity(ctx, ledger.Sync)
	return nil
}

// ExportedOptions may be changed from another package.
var ExportedOptions = workflow.ActivityOptions{HeartbeatTimeout: time.Minute}

var reassigned = workflow.ActivityOptions{HeartbeatTimeout: time.Minute}

func init() { reassigned = workflow.ActivityOptions{} }

func pair() (workflow.ActivityOptions, int) { return workflow.ActivityOptions{}, 0 }

func otherPackageOptions() workflow.ActivityOptions { return payments.Options() }

func panics() workflow.ActivityOptions { panic("no options") }

func named() (o workflow.ActivityOptions) { return }

func built() workflow.ActivityOptions {
	o := workflow.ActivityOptions{HeartbeatTimeout: time.Minute}
	return o
}

func Options(ctx workflow.Context, given workflow.ActivityOptions, every time.Duration) error {
	unset := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: time.Hour})
	workflow.ExecuteActivity(unset, payments.Charge)

	zero := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{HeartbeatTimeout: 0 * time.Second})
	workflow.ExecuteActivity(zero, payments.Charge)

	positionalZero := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{"q", 0, 0, time.Hour, 0, nil})
	workflow.ExecuteActivity(positionalZero, payments.Charge)

	mutated := workflow.ActivityOptions{HeartbeatTimeout: time.Minute}
	mutated.HeartbeatTimeout = 0
	workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, mutated), payments.Charge)

	addressed := workflow.ActivityOptions{HeartbeatTimeout: time.Minute}
	clear(&addressed)
	workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, addressed), payments.Charge)

	var declared workflow.ActivityOptions
	declared.HeartbeatTimeout = every
	workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, declared), payments.Charge)

	fromPair, _ := pair()
	workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, fromPair), payments.Charge)

	counted := workflow.ActivityOptions{HeartbeatTimeout: time.Minute}
	for i := range 2 {
		counted.HeartbeatTimeout *= time.Duration(i)
	}
	workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, counted), payments.Charge)

	ranged := workflow.ActivityOptions{HeartbeatTimeout: time.Minute}
	for _, ranged = range []workflow.ActivityOptions{{}} {
	}
	workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, ranged), payments.Charge)

	workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, given), payments.Charge)
	workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, ExportedOptions), payments.Charge)
	workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, reassigned), payments.Charge)
	workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, otherPackageOptions()), payments.Charge)
	workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, payments.Options()), payments.Charge)
	workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, panics()), payments.Charge)
	workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, named()), payments.Charge)
	workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, built()), payments.Charge)
	workflow.ExecuteActivity(workflow.WithActivityOptions(pair2(ctx)), payments.Charge)
	return nil
}

func clear(o *workflow.ActivityOptions) { *o = workflow.ActivityOptions{} }

func pair2(ctx workflow.Context) (workflow.Context, workflow.ActivityOptions) {
	return ctx, workflow.ActivityOptions{HeartbeatTimeout: time.Minute}
}

// Greeter's method, a func value and a func field name no function we can follow.
type Greeter interface {
	Greet(ctx context.Context) error
}

type holder struct {
	run func(context.Context) error
}

func Targets(ctx workflow.Context, g Greeter, fn func(context.Context) error, h holder) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{HeartbeatTimeout: time.Minute})
	workflow.ExecuteActivity(ctx, "Charge")
	workflow.ExecuteActivity(ctx, fn)
	workflow.ExecuteActivity(ctx, g.Greet)
	workflow.ExecuteActivity(ctx, h.run)
	workflow.ExecuteActivity(ctx, Greeter.Greet)
	return nil
}

func Contexts(ctx workflow.Context) error {
	// A parameter context is unknown.
	workflow.ExecuteActivity(ctx, payments.Charge)

	// A local activity has no heartbeat timeout to misuse.
	lctx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{HeartbeatTimeout: time.Minute})
	lctx = workflow.WithLocalActivityOptions(lctx, workflow.LocalActivityOptions{StartToCloseTimeout: time.Minute})
	workflow.ExecuteLocalActivity(lctx, payments.Charge)

	// Only local options applied: no activity options to read.
	only := workflow.WithLocalActivityOptions(ctx, workflow.LocalActivityOptions{StartToCloseTimeout: time.Minute})
	workflow.ExecuteActivity(only, payments.Charge)

	// A context reconfigured by a helper is unknown.
	hb := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{HeartbeatTimeout: time.Minute})
	hb = configure(hb)
	workflow.ExecuteActivity(hb, payments.Charge)

	// A field helper may change what the options said: here the timeout itself.
	field := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{HeartbeatTimeout: time.Minute})
	field = workflow.WithHeartbeatTimeout(field, 0)
	workflow.ExecuteActivity(field, payments.Charge)

	// A field helper on a parameter context leaves it unknown.
	workflow.ExecuteActivity(workflow.WithWorkflowID(ctx, "renewal"), payments.Charge)

	// A call inside a closure is not walked.
	workflow.Go(hb, func(gctx workflow.Context) {
		inner := workflow.WithActivityOptions(gctx, workflow.ActivityOptions{HeartbeatTimeout: time.Minute})
		workflow.ExecuteActivity(inner, payments.Charge)
	})
	return nil
}

func configure(ctx workflow.Context) workflow.Context { return ctx }

// optionsFor may be called with a zero timeout, and a method's timeout may
// read its receiver, so neither pins the timeout.
func optionsFor(hb time.Duration) workflow.ActivityOptions {
	return workflow.ActivityOptions{StartToCloseTimeout: time.Hour, HeartbeatTimeout: hb}
}

type profile struct{ every time.Duration }

func (p profile) options() workflow.ActivityOptions {
	return workflow.ActivityOptions{HeartbeatTimeout: p.every}
}

func Factories(ctx workflow.Context, p profile) error {
	workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, optionsFor(0)), payments.Charge)
	workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, p.options()), payments.Charge)
	return nil
}

// HandoffActivities give their context, or what they dispatch to, to code that
// may heartbeat with it where we can't see.
type HandoffActivities struct {
	last    context.Context
	cancel  context.CancelFunc
	byID    map[string]context.Context
	syncer  ledger.Syncer
	step    func(context.Context) error
	stepper *stepper
}

var (
	contexts = make(chan context.Context)
	jobs     = make(chan job)
	current  context.Context
)

type job struct{ ctx context.Context }

// pump heartbeats for whatever context is sent to it.
func pump() {
	for c := range contexts {
		activity.RecordHeartbeat(c)
	}
}

func (a *HandoffActivities) Send(ctx context.Context) error { // want Send:"may heartbeat"
	contexts <- ctx
	return nil
}

func (a *HandoffActivities) Queue(ctx context.Context) error { // want Queue:"may heartbeat"
	jobs <- job{ctx: ctx}
	return nil
}

func (a *HandoffActivities) Batched(ctx context.Context) error { // want Batched:"may heartbeat"
	for _, c := range []context.Context{ctx} {
		jobs <- job{c}
	}
	return nil
}

func (a *HandoffActivities) Keep(ctx context.Context) error { // want Keep:"may heartbeat"
	a.last = ctx
	return nil
}

func (a *HandoffActivities) Global(ctx context.Context) error { // want Global:"may heartbeat"
	current = ctx
	return nil
}

func (a *HandoffActivities) Index(ctx context.Context) error { // want Index:"may heartbeat"
	a.byID["transfer"] = ctx
	return nil
}

func (a *HandoffActivities) Derive(ctx context.Context) error { // want Derive:"may heartbeat"
	a.last, a.cancel = context.WithCancel(ctx)
	return nil
}

// Report hands an injected Syncer to a package without the SDK, which calls it.
func (a *HandoffActivities) Report(ctx context.Context) error { // want Report:"may heartbeat"
	return ledger.Sync(ctx, a.syncer)
}

// Steps hands it a func value.
func (a *HandoffActivities) Steps(ctx context.Context) error { // want Steps:"may heartbeat"
	return ledger.Each(ctx, a.step)
}

// stepper heartbeats when ledger.RunAll calls it through its type parameter.
type stepper struct{}

func (*stepper) Sync(ctx context.Context) error { // want Sync:"heartbeats"
	activity.RecordHeartbeat(ctx)
	return nil
}

func (a *HandoffActivities) Batch(ctx context.Context) error { // want Batch:"heartbeats"
	return ledger.RunAll(ctx, a.stepper, 3)
}

func Handoffs(ctx workflow.Context, h *HandoffActivities) error { // want Handoffs:"heartbeats"
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{HeartbeatTimeout: time.Minute})
	workflow.ExecuteActivity(ctx, h.Send)
	workflow.ExecuteActivity(ctx, h.Queue)
	workflow.ExecuteActivity(ctx, h.Batched)
	workflow.ExecuteActivity(ctx, h.Keep)
	workflow.ExecuteActivity(ctx, h.Global)
	workflow.ExecuteActivity(ctx, h.Index)
	workflow.ExecuteActivity(ctx, h.Derive)
	workflow.ExecuteActivity(ctx, h.Report)
	workflow.ExecuteActivity(ctx, h.Steps)
	workflow.ExecuteActivity(ctx, h.Batch)
	return nil
}
