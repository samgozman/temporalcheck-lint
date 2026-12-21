# registration

Two checks on worker registrations:

- **Duplicates (on by default).** An activity or workflow registered twice on the same worker makes the SDK panic at startup with `activity type "X" is already registered`, so every pod crash-loops.
- **Completeness (opt-in, `require-complete`).** A registered workflow that executes an activity or child workflow its worker never registers fails every run with `ActivityNotRegisteredError`. The Temporal test environment registers activities itself, so tests stay green.

## Duplicates

The usual cause is a clean git merge. Two branches each add the same `RegisterActivity` lines a few lines apart, git merges them without a conflict, and only the merged result registers twice. Neither branch's CI saw the duplicate.

### Example

```go
w := worker.New(c, "payments", worker.Options{})
w.RegisterActivity(acts.Charge)
w.RegisterActivity(acts.Refund)
// ... lines added by a parallel branch ...
w.RegisterActivity(acts.Charge)
```

```
main.go:16  RegisterActivity: activity "Charge" is already registered on worker "w" by acts.Charge at cmd/main.go:13; the SDK panics at startup (duplicate)
```

### What counts as the same registration

The check mirrors how the SDK names what it registers (`getFunctionName` in the SDK's `internal` package), not Go identity:

- **A function or method registers its bare name.** The SDK drops the package and receiver, so `transfers.Charge` and `ledger.Charge` on two different types both register `"Charge"` and collide.
- **A pointer to a struct registers each exported activity method**, promoted methods included. Registering `&TransferActivities{}` and then `acts.Refund` collides on `"Refund"`, in either order. A method that isn't a valid activity (the wrong results, or a `workflow.Context` first parameter, as for a workflow kept on the struct) registers no name.
- **`RegisterOptions.Name` replaces a function's name**, and is a **prefix** for each method of a struct.
- **Activities and workflows are separate registries.** An activity and a workflow may share a name.
- **`DisableAlreadyRegisteredCheck: true`** makes that call never panic, so it is never reported. It still registers its name, so a later plain registration of that name is reported.

A registration is compared only with earlier ones **in the same block or an enclosing block**, which always run first. Registrations in sibling `if`/`else` arms or `switch` cases are never compared.

### Through helpers

A function that takes a `worker.Worker`, `worker.Registry`, `worker.ActivityRegistry` or `worker.WorkflowRegistry` and registers on it counts as registering on the worker its caller passes. That holds across packages: the helper's registrations travel as [analysis facts](https://pkg.go.dev/golang.org/x/tools/go/analysis#hdr-Modular_analysis_with_Facts).

- A duplicate between a helper and its caller, or between two calls to helpers, is reported at the caller's later call. The message names where the helper registers.
- A duplicate inside one helper is reported once, inside the helper.

## Completeness (`require-complete`)

For each worker made with `worker.New`, the check collects what it registers and, for every registered workflow, what that workflow executes, then reports each execution the worker can't serve.

```go
w := worker.New(c, "payments", worker.Options{})
w.RegisterWorkflow(renewals.RenewalWorkflow)
w.RegisterActivity(acts.Charge)
// renewals.RenewalWorkflow also executes acts.Refund
```

```
main.go:14  RegisterWorkflow: workflow "RenewalWorkflow" executes activity "Refund" (renewals/renewals.go:33) that is not registered on worker "w"; every execution fails with ActivityNotRegisteredError (require-complete)
```

A workflow missing several targets gets one diagnostic listing them all: golangci-lint keeps one issue per line.

- **What a workflow executes** is closed over the functions it calls, in its own package and others, through analysis facts. It covers `workflow.ExecuteActivity`, `workflow.ExecuteChildWorkflow`, and `workflow.ExecuteLocalActivity` called with a name. A local activity given as a function runs in-process and needs no registration.
- **Names match the SDK's lookup**, as for duplicates: `x.Charge` is satisfied by any registered `Charge`, by a struct that has it, or by a function registered under another `Name` (the SDK aliases the function's own name). A constant string target is its own name.
- **Another task queue runs on another worker.** An execution is skipped when its context argument routes it inline: `workflow.WithActivityOptions(ctx, workflow.ActivityOptions{TaskQueue: …})`, `workflow.WithChildOptions` with a `TaskQueue` or a `Namespace`, `workflow.WithTaskQueue(ctx, …)` or `workflow.WithWorkflowTaskQueue(ctx, …)`. Otherwise, when the workflow's package, or a package it imports, routes that kind anywhere (one of those helpers, or `TaskQueue`/`Namespace` set on the options), executions of that kind are skipped too. The SDK's own packages don't count. Inline options that set no queue decide nothing: the SDK keeps the queue already on the context. The same holds through helpers: an execution a helper in another package makes on the caller's context is skipped when the caller routes that kind.
- **Report:** at the `RegisterWorkflow` call, naming each missing target and the file and line that executes it.

### Suggested fix

When the worker already registers a sibling of the missing target, the diagnostic carries a fix that registers it the same way, next to that sibling:

- a method on a value of the same receiver type (`acts.Charge` registered, `acts.Refund` missing → `w.RegisterActivity(acts.Refund)`);
- a function from a package the worker already registers from (`payments.Notify` → `w.RegisterActivity(payments.Settle)`).

`golangci-lint run --fix` applies it. A name two workflows both miss is inserted once.

### What it never reports

A worker whose registrations aren't all in view is skipped for the kind it can't see:

- a dynamic registration (`RegisterDynamicActivity`/`RegisterDynamicWorkflow`);
- a target or `RegisterOptions` it can't resolve;
- a worker passed to a function it can't follow, stored in a field, returned, or assigned more than once;
- a worker not made by `worker.New` in the same function (a parameter, or a copy).

An execution it can't name (a func value, a non-constant string) is skipped on its own; that can't make another one look missing.

## Settings

| Key                | Default | Description |
|--------------------|---------|-------------|
| `disabled`         | `false` | Turn the analyzer off entirely |
| `require-complete` | `false` | Also flag a registered workflow that executes an activity or child workflow its worker never registers |

## Limitations

The analyzer skips what it can't resolve, so a clean result is not proof:

- **A target or name it can't read** is skipped: a func value or func-typed field, an `interface{}` value, a `RegisterOptions` value that isn't a literal, or a non-constant `Name`.
- **A worker it can't follow** is skipped: one held in a struct field, or a variable assigned more than one worker.
- **Loops are not unrolled.** A registration inside a loop body isn't compared with one after the loop.
- **Run it on the merged code.** A merge duplicate exists in neither branch, so a PR check catches it only if it lints the merge result (a merge queue, or a rebased branch). Lint the default branch too.
- **Don't filter it to new lines.** A completeness finding is reported at the unchanged `RegisterWorkflow` line in the worker, even when the change that caused it (a new `ExecuteActivity`) is in a workflow package. `--new-from-rev`, `--new-from-patch` and `new: true` hide it. Run the check on the whole tree.
- **Workers sharing a task queue.** Completeness assumes one worker serves its queue. If two binaries poll one queue and split the registrations on purpose, silence the registration with `//nolint:temporalcheck`. The `--fix` suggestion then leaves out what that workflow executes.
- **Deploy order isn't checked.** A registration added in the same release still fails while old pods without it pick up tasks during a rolling deploy. Guard the new execution with `workflow.GetVersion`.
