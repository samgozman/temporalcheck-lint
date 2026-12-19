# heartbeat

Flags a `workflow.ExecuteActivity` call whose activity options set a `HeartbeatTimeout` when the activity it runs never calls `activity.RecordHeartbeat`, directly or through anything it calls.

A heartbeat timeout only makes sense for an activity that heartbeats. Without heartbeats the server fails the attempt once the timeout passes, so a healthy activity that runs longer than the timeout is killed and retried, and one that runs shorter never benefits from it.

## Example

```go
func (a *TransferActivities) Charge(ctx context.Context, amount int) error {
	return a.gateway.Charge(amount) // long call, no heartbeat
}

ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
	StartToCloseTimeout: time.Hour,
	HeartbeatTimeout:    time.Minute,
})
workflow.ExecuteActivity(ctx, transfers.Charge, 10)
```

```
workflows/payments.go:31  activity "Charge" never calls activity.RecordHeartbeat, so the HeartbeatTimeout set at workflows/payments.go:27 can't work as intended; heartbeat from the activity or drop the timeout (heartbeat)
```

Fix it by calling `activity.RecordHeartbeat(ctx, ...)` while the activity works (a ticker goroutine is the usual shape), or by dropping `HeartbeatTimeout`.

## Settings

The check is opt-in.

| Key       | Default | Description |
|-----------|---------|-------------|
| `enabled` | `false` | Turn the analyzer on |

It is off by default because some of what makes a timeout correct can't be seen from the code: a worker interceptor that heartbeats for every activity, or a task token handed to another process. Even without them it can misreport in the cases listed under Limitations.

## How it works

- **The options.** The context is tracked within the function (the same flow analysis as `optionscontext`): `ctx = workflow.WithActivityOptions(ctx, opts)`, or the helper inline in the `ExecuteActivity` call, through a qualified, aliased or dot import. `opts` must resolve to one `workflow.ActivityOptions` literal: written in place, an unexported variable initialized with one and never assigned, field-assigned or address-taken afterwards, or a call to a function or method in the same package that returns one. The `HeartbeatTimeout` value must not read a parameter or the receiver of the function that builds the literal, the workflow or a factory (`opts(0)`, or an input field, may turn it off). `HeartbeatTimeout` counts as set unless it is a constant zero; any other value that isn't constant counts as set. A constant `HeartbeatTimeout` no shorter than a constant `StartToCloseTimeout` or `ScheduleToCloseTimeout` is skipped: the attempt closes before it could fire.
- **Which options are in force.** A context reassigned later in a loop, or between a label and a `goto` that targets it, has no one set of options at a call that may run after the reassignment, and is skipped.
- **The activity.** A function, a method value (also on a typed nil pointer, `var acts *TransferActivities; acts.Charge`), a method expression, or a generic instance. Its body is followed through every function and method of the same package it refers to (recursion included), including closures and goroutines, functions handed on as values, and the methods of values it builds or passes where a non-empty interface, or a type parameter constrained by one, is expected (an `io.Reader` that heartbeats as it is copied).
- **Other packages.** Every package is analyzed, so an exported function that heartbeats, directly or transitively, exports a fact, and one that may heartbeat exports a weaker one. A function with no fact never heartbeats. The SDK's own packages are leaves: only `activity.RecordHeartbeat` heartbeats there.
- **What counts as "may heartbeat".** Nothing is reported for an activity that may heartbeat where the check can't see:
  - it, or a function it calls, calls an interface method or a func value and passes it a context: a `context.Context`, an interface that embeds it, or a type that wraps one;
  - it sends its context on a channel, stores it in a field, map, slice element or package variable, or puts it in a composite literal;
  - it hands a func value that names no function, or a value that is or holds anywhere inside it (a slice, map, array, channel, pointer or struct field) an interface other than a context or an error, or a func, to a function that calls through such a value (`ledger.Run(ctx, steps)` with `steps []Step`). For a standard-library callee only a func value or a non-empty interface handed to it directly counts: the interfaces inside its own types are its plumbing, so `http.DefaultClient.Do(req)` or `slog.InfoContext(ctx, msg, args...)` doesn't hide a missing heartbeat;
  - it completes asynchronously: it refers to `activity.ErrResultPending` or an activity info's `TaskToken`, so whoever holds the token heartbeats through the client.

## Limitations

These are why the check is opt-in. Each is a known false positive:

- **One options struct for quick and long activities.** When the same options run an activity that heartbeats and a quick one that doesn't, the quick one is reported, though its timeout does no harm.
- **Heartbeats through an interface injected into a library without the SDK.** A package that doesn't import the Temporal SDK, directly or transitively, can only heartbeat through code it is handed. Its calls through interfaces it holds are treated as never heartbeating, a deliberate trade against noise from every database driver and RPC client. So a receiver built around an injected progress reporter (`svc.Reconcile(ctx)`) is not followed; only what the activity passes as an argument is.
- **Heartbeats added outside the activity.** A wrapper applied at registration (`w.RegisterActivity(withHeartbeat(a.Settle))`) or an `ActivityInboundInterceptor` that heartbeats for every activity is invisible. Leave the check off on such a worker, or silence it with `//nolint:temporalcheck`.
- **Calls with no context.** A call through an interface or a func value that receives no context is assumed not to heartbeat, so a reporter holding a context captured earlier is missed unless it is built in the activity or passed where an interface is expected.
- **Context escapes not listed above.** A context returned to a caller, or passed to `append` and stored through the result, is not treated as escaping.
- **A parameter copied first.** A `HeartbeatTimeout` copied from a parameter into a local (`hb := in.HeartbeatTimeout`) is still reported.

Where it stays silent:

- **Intra-procedural options.** The SDK's single-field helpers are followed: `workflow.WithWorkflowID` and the other child-workflow ones keep the activity options; an activity one such as `workflow.WithHeartbeatTimeout` may change them, so the call is skipped. A context configured by your own helper that returns it, a parameter context, an options value from another package, an exported package variable, or one built by more than a returned literal is skipped.
- **Unresolvable targets.** An activity named by string, a func value, a func-typed field or an interface method is skipped.
- **`ExecuteActivity` inside a closure** (`workflow.Go`, a callback) is not checked.
- **`--new-from-rev`** hides a finding on an unchanged line whose cause changed in another package (an activity that stopped heartbeating).
