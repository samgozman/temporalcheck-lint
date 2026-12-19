# registration

Flags an activity or workflow **registered twice on the same worker**. The SDK panics at startup with `activity type "X" is already registered`, so every pod crash-loops.

The usual cause is a clean git merge. Two branches each add the same `RegisterActivity` lines a few lines apart, git merges them without a conflict, and only the merged result registers twice. Neither branch's CI saw the duplicate.

## Example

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

## What counts as the same registration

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

## Settings

| Key        | Default | Description |
|------------|---------|-------------|
| `disabled` | `false` | Turn the analyzer off entirely |

## Limitations

The check skips what it can't resolve, so a clean result is not proof:

- **A target or name it can't read** is skipped: a func value or func-typed field, an `interface{}` value, a `RegisterOptions` value that isn't a literal, or a non-constant `Name`.
- **A worker it can't follow** is skipped: one held in a struct field, or a variable assigned more than one worker.
- **Loops are not unrolled.** A registration inside a loop body isn't compared with one after the loop.
- **Run it on the merged code.** A merge duplicate exists in neither branch, so a PR check catches it only if it lints the merge result (a merge queue, or a rebased branch). Lint the default branch too.
