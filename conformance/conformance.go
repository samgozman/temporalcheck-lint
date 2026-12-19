// Package conformance is a compile-time contract test against the real Temporal
// SDK. It is a separate module so the SDK's dependency tree stays out of the main
// module and the offline test stub. CI builds it and Dependabot bumps the SDK,
// so a breaking signature change fails here — the cue to update the stub.
package conformance

import (
	"context"
	"time"

	"github.com/google/uuid"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

// execargs/stringtarget/lossynumber/nonserializable read each workflow.* target+args
// call as (ctx, target, args...). These assignments stop compiling if the real SDK changes
// that shape; keep them in sync with the stub at testdata/temporalsdk.
var (
	_ func(workflow.Context, interface{}, ...interface{}) workflow.Future              = workflow.ExecuteActivity
	_ func(workflow.Context, interface{}, ...interface{}) workflow.Future              = workflow.ExecuteLocalActivity
	_ func(workflow.Context, interface{}, ...interface{}) workflow.ChildWorkflowFuture = workflow.ExecuteChildWorkflow
	_ func(workflow.Context, interface{}, ...interface{}) error                        = workflow.NewContinueAsNewError
)

// searchattribute reads workflow.UpsertTypedSearchAttributes /
// workflow.UpsertSearchAttributes as the calls a workflow makes to set search
// attributes, scanning their arguments for the configured attribute name (a
// key-constructor argument or a map key). These assignments stop compiling if the
// real SDK changes either shape or the typed key/ValueSet shape; keep them in sync
// with the stub at internal/sdkstub.
var (
	_ func(workflow.Context, map[string]interface{}) error            = workflow.UpsertSearchAttributes
	_ func(workflow.Context, ...temporal.SearchAttributeUpdate) error = workflow.UpsertTypedSearchAttributes
	_ temporal.SearchAttributeUpdate                                  = temporal.NewSearchAttributeKeyKeyword("k").ValueSet("v")
	_ temporal.SearchAttributeUpdate                                  = temporal.NewSearchAttributeKeyString("k").ValueSet("v")
)

// The strict-tests checks read each TestWorkflowEnvironment mock setup as
// (target, matchers...). These assignments stop compiling if the real SDK
// changes that shape or moves the type out of testsuite; keep them in sync with
// the testsuite stub at testdata/temporalsdk.
var testEnv *testsuite.TestWorkflowEnvironment

var (
	_ func(interface{}, ...interface{}) *testsuite.MockCallWrapper = testEnv.OnActivity
	_ func(interface{}, ...interface{}) *testsuite.MockCallWrapper = testEnv.OnWorkflow
)

// optionsdiscard reads each With*Options call as (ctx, options) returning a new
// Context. These assignments stop compiling if the real SDK changes that shape
// — e.g. if a call started mutating ctx in place — which is the cue to revisit
// the check; keep the option types in sync with the stub at testdata/temporalsdk.
var (
	_ func(workflow.Context, workflow.ActivityOptions) workflow.Context      = workflow.WithActivityOptions
	_ func(workflow.Context, workflow.LocalActivityOptions) workflow.Context = workflow.WithLocalActivityOptions
	_ func(workflow.Context, workflow.ChildWorkflowOptions) workflow.Context = workflow.WithChildOptions
)

// activitytimeout reads the two required-timeout fields off each options struct.
// These references stop compiling if the real SDK renames or drops either field —
// the cue to update the stub and the check's requiredTimeouts list. The values are
// discarded; this is a compile-time field-existence assertion only.
var (
	_ = workflow.ActivityOptions{}.StartToCloseTimeout
	_ = workflow.ActivityOptions{}.ScheduleToCloseTimeout
	_ = workflow.LocalActivityOptions{}.StartToCloseTimeout
	_ = workflow.LocalActivityOptions{}.ScheduleToCloseTimeout
)

// futureget reads the Get method off each result type whose returned error must
// not be discarded. These interface method expressions stop compiling if the
// real SDK renames Get, drops it from one of these types, or changes its
// signature (Future/ChildWorkflowFuture take a ctx; EncodedValue does not) — the
// cue to update the stub and the check's receiverTypes map.
var (
	_ func(workflow.Future, workflow.Context, interface{}) error              = workflow.Future.Get
	_ func(workflow.ChildWorkflowFuture, workflow.Context, interface{}) error = workflow.ChildWorkflowFuture.Get
	_ func(converter.EncodedValue, interface{}) error                         = converter.EncodedValue.Get
)

// workflowstate identifies a workflow definition by its leading workflow.Context
// parameter and treats the closures nested in it -- workflow.Go coroutines, Await
// conditions and Selector callbacks -- as workflow code too. The analyzer matches
// the context type (exercised above), not these functions; these assignments are
// a stub-fidelity guard, so the testdata/temporalsdk stub keeps mirroring the
// real SDK shape that the fixtures rely on, and stop compiling if it drifts.
var selector workflow.Selector

var (
	_ func(workflow.Context, func(workflow.Context))                 = workflow.Go
	_ func(workflow.Context, func() bool) error                      = workflow.Await
	_ func(workflow.Context) workflow.Selector                       = workflow.NewSelector
	_ func(workflow.Future, func(workflow.Future)) workflow.Selector = selector.AddFuture
	_ func(workflow.Context)                                         = selector.Select
)

// execargs/stringtarget/lossynumber/nonserializable resolve the workflow target of the
// client.Client entry points: ExecuteWorkflow read as (ctx, options, target,
// args...) and SignalWithStartWorkflow read as (ctx, id, signalName, signalArg,
// options, target, args...). These method expressions stop compiling if the real
// SDK changes those shapes or moves either method off client.Client — the cue to
// update the stub and the checks' client entries; keep the client stub at
// testdata/temporalsdk in sync.
var temporalClient client.Client

var (
	_ func(context.Context, client.StartWorkflowOptions, interface{}, ...interface{}) (client.WorkflowRun, error)                              = temporalClient.ExecuteWorkflow
	_ func(context.Context, string, string, interface{}, client.StartWorkflowOptions, interface{}, ...interface{}) (client.WorkflowRun, error) = temporalClient.SignalWithStartWorkflow
)

// workeroptions reads worker.New as (client, taskQueue, options) -- the options
// literal is the third argument the require-options check inspects -- and the
// concurrency-limit fields off worker.Options (re-exported from internal as an
// alias, like workflow.Context). These references stop compiling if the real SDK
// changes worker.New's shape or renames/drops any field, the cue to update the
// stub and the check's panicFields/concurrencyFields lists.
var (
	_ func(client.Client, string, worker.Options) worker.Worker = worker.New

	_ = worker.Options{}.MaxConcurrentActivityExecutionSize
	_ = worker.Options{}.MaxConcurrentWorkflowTaskExecutionSize
	_ = worker.Options{}.MaxConcurrentActivityTaskPollers
	_ = worker.Options{}.MaxConcurrentWorkflowTaskPollers
	_ = worker.Options{}.MaxConcurrentLocalActivityExecutionSize
)

// registration reads each Register* call as (target[, options]) on a value whose
// method resolves to worker.ActivityRegistry / worker.WorkflowRegistry, and the
// Name and DisableAlreadyRegisteredCheck fields of the two options structs
// (aliases of internal types). These references stop compiling if the real SDK
// moves the methods off those interfaces, changes their shape, or renames a
// field -- the cue to update the stub and the analyzer's method table.
var (
	_ func(worker.ActivityRegistry, interface{})                                  = worker.ActivityRegistry.RegisterActivity
	_ func(worker.ActivityRegistry, interface{}, activity.RegisterOptions)        = worker.ActivityRegistry.RegisterActivityWithOptions
	_ func(worker.ActivityRegistry, interface{}, activity.DynamicRegisterOptions) = worker.ActivityRegistry.RegisterDynamicActivity
	_ func(worker.WorkflowRegistry, interface{})                                  = worker.WorkflowRegistry.RegisterWorkflow
	_ func(worker.WorkflowRegistry, interface{}, workflow.RegisterOptions)        = worker.WorkflowRegistry.RegisterWorkflowWithOptions
	_ func(worker.WorkflowRegistry, interface{}, workflow.DynamicRegisterOptions) = worker.WorkflowRegistry.RegisterDynamicWorkflow

	_ worker.Registry = worker.Worker(nil)

	_ = activity.RegisterOptions{}.Name
	_ = activity.RegisterOptions{}.DisableAlreadyRegisteredCheck
	_ = activity.RegisterOptions{}.SkipInvalidStructFunctions
	_ = workflow.RegisterOptions{}.Name
	_ = workflow.RegisterOptions{}.DisableAlreadyRegisteredCheck
)

// registration's require-complete check reads TaskQueue off the activity and
// child-workflow options, a child's Namespace, and the WithTaskQueue and
// WithWorkflowTaskQueue helpers (an execution on another queue runs on another
// worker), and resolves each Execute* target to the name the worker must have
// registered. These references stop compiling if the real SDK renames or drops
// any of them.
var (
	_                                                 = workflow.ActivityOptions{}.TaskQueue
	_                                                 = workflow.ChildWorkflowOptions{}.TaskQueue
	_                                                 = workflow.ChildWorkflowOptions{}.Namespace
	_                                                 = workflow.ChildWorkflowOptions{}.WorkflowID
	_ func(workflow.Context, string) workflow.Context = workflow.WithTaskQueue
	_ func(workflow.Context, string) workflow.Context = workflow.WithWorkflowTaskQueue
)

// ctxflow keeps the options already on a context through the SDK's
// single-field helpers, so heartbeat still sees the HeartbeatTimeout after one.
var (
	_ func(workflow.Context, string) workflow.Context        = workflow.WithWorkflowID
	_ func(workflow.Context, time.Duration) workflow.Context = workflow.WithHeartbeatTimeout
)

// workflowid reads the ID field of the start options and the WorkflowID field of
// the child options (aliases of internal types), and treats workflow.Now and the
// random uuid constructors as sources that change on every call. These
// references stop compiling if the real SDK renames or drops either field or
// changes Now, or if github.com/google/uuid (an SDK dependency, stubbed in
// internal/uuidstub) changes a constructor's shape.
var (
	_                                  = client.StartWorkflowOptions{}.ID
	_                                  = workflow.ChildWorkflowOptions{}.WorkflowID
	_ func(workflow.Context) time.Time = workflow.Now
	_ func() uuid.UUID                 = uuid.New
	_ func() string                    = uuid.NewString
	_ func() (uuid.UUID, error)        = uuid.NewRandom
	_ func() (uuid.UUID, error)        = uuid.NewV7
	_ func() (uuid.UUID, error)        = uuid.NewUUID
	_ func() (uuid.UUID, error)        = uuid.NewV6
	_ func(uuid.UUID, error) uuid.UUID = uuid.Must
	_ func(uuid.UUID) string           = uuid.UUID.String
)

// heartbeat reads HeartbeatTimeout (and the close timeouts it is compared with)
// off the activity options, and looks for activity.RecordHeartbeat in the
// executed activity's body, and treats asynchronous completion
// (ErrResultPending, Info.TaskToken) as "may heartbeat". These references stop
// compiling if the real SDK renames any of them or changes their shape.
var (
	_                                       = workflow.ActivityOptions{}.HeartbeatTimeout
	_ func(context.Context, ...interface{}) = activity.RecordHeartbeat
	_ error                                 = activity.ErrResultPending
	_ []byte                                = activity.Info{}.TaskToken
	_ func(context.Context) activity.Info   = activity.GetInfo
)
