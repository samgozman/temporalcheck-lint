# workflowid

Opt-in (`enabled: true`). Flags a workflow ID built from a random or time-based source:

- `client.StartWorkflowOptions.ID`
- `workflow.ChildWorkflowOptions.WorkflowID`

Temporal deduplicates starts by workflow ID. An ID that is new on every call (`uuid.New()`, `time.Now()`) turns that off. When an HTTP request, a queue message or an activity that starts a workflow is retried after the start already went through, the retry starts the same work a second time instead of getting `WorkflowExecutionAlreadyStarted` back. For a child workflow built from `uuid.New` or `time.Now`, the ID differs when the parent replays; the SDK looks the child up by that ID, so the worker fails with a non-determinism error.

## Example

```go
func (h *Handler) Charge(w http.ResponseWriter, r *http.Request) {
	id := uuid.NewString()
	h.client.ExecuteWorkflow(r.Context(), client.StartWorkflowOptions{
		ID:        id,
		TaskQueue: "payments",
	}, ChargeWorkflow, req)
}
```

```
handler.go:14  StartWorkflowOptions.ID is built from uuid.NewString (through id), so a retried start never deduplicates; derive the ID from the request (workflow-id)
```

Derive the ID from what identifies the work: `"charge-" + req.OrderID`, or `uuid.NewSHA1(ns, []byte(req.OrderID))` if it must be a UUID. A child ID can be built from the parent's input or the parent's own workflow ID, or left empty for the SDK default.

## What counts as random or time-based

The sources are `uuid.New`, `uuid.NewString`, `uuid.NewRandom`, `uuid.NewUUID`, `uuid.NewV6` and `uuid.NewV7` from `github.com/google/uuid` (also inside `uuid.Must(...)`), `time.Now`, and `workflow.Now` for `StartWorkflowOptions.ID`. The ID is built from one when the value is, recursively:

- the call itself;
- a method called on one (`.String()`, `.Unix()`, `.Format(...)`, `.UTC().UnixNano()`), also as a method expression (`uuid.UUID.String(uuid.New())`);
- `fmt.Sprintf`/`Sprint`/`Sprintln`/`Appendf`/`Append`/`Appendln`, any `strconv` function, or a `strings` function that keeps its input (`Join`, `ToUpper`, `ToLower`, `ToTitle`, `Clone`, `Replace`, `ReplaceAll`, `Repeat`, `Trim*`) with one among the arguments, including inside a composite literal argument (`strings.Join([]string{acct, uuid.NewString()}, "-")`);
- a type conversion of one;
- a `+` concatenation with one on either side;
- a local variable of the same function (or package-level function literal), assigned exactly once from one (`id := uuid.NewString()`, `id, err := uuid.NewRandom()`, or `var id string` and one later `id = ...`).

In a `StartWorkflowOptions.ID`, a time bucket of an hour or coarser is deliberate, not a per-call value, so the walk stops at:

- a calendar field: `Year`, `Month`, `Day`, `YearDay`, `ISOWeek`, `Weekday`, `Hour` or `Location` (`fmt.Sprintf("statement-%s-%d", acct, time.Now().Year())`);
- `Format` or `AppendFormat` with a constant layout that has no minute, second or fractional-second component (`time.Now().Format("2006-01-02")`, `time.DateOnly`, `"2006010215"`). The layout is classified by the `time` package itself: two times that differ only below the hour must format the same. A literal digit Go reads as a minute or second verb (`"v4-2006"`) makes the layout fine-grained;
- `Truncate` or `Round` to a constant duration of at least an hour (`time.Now().Truncate(24 * time.Hour)`).

A layout or duration that isn't a constant is still reported. A helper that returns the start of the day is not followed (see Limitations), so it isn't reported either. A child's `WorkflowID` gets no such pass: a parent that replays in a later hour or day builds a different ID.

Both a keyed literal field (`ID: ...`, `WorkflowID: ...`) and an assignment to the field (`opts.ID = ...`, `opts.ID += ...`) are checked, also through a struct that embeds the options or a type defined from them (`type opts client.StartWorkflowOptions`). The diagnostic is at the value. `_test.go` files are skipped: a test wants a fresh run every time.

## Why it is opt-in

Whether a fresh ID is a bug depends on what the start means, which the code doesn't say. An operator endpoint that kicks off a batch job, a scheduler tick, or a load-test driver may want a new run on every call. Turn the check on, then mark the intended cases with `allow-in` or `//nolint:temporalcheck`.

## Fan-outs: `allow-in`

Some code wants a fresh run every time: a scheduler tick that starts one run per tick, a load-test driver. Name those functions in `allow-in`, a list of regexps matched against the enclosing function's name. A method is matched as `Type.Method` (no pointer, no type parameters). The patterns are not anchored: write `^Scheduler\.Tick$` to match one method.

```yaml
workflowid:
  enabled: true
  allow-in:
    - ^FanOut
    - ^Scheduler\.Tick$
```

For a single call, `//nolint:temporalcheck` on the line does the same.

## When a deterministic ID is wrong

A fixed ID reuses the workflow ID across runs, which is what deduplication needs, but a workflow that keys external state on its own workflow ID alone (a cache entry, an object-storage path, a lock) then shares that state with every earlier run of the same ID. A re-run after the first one finished, or a reset, picks up the old run's results. Either include the run ID in the external key (`workflow.GetInfo(ctx).WorkflowExecution.RunID`), or, if every start really should be a separate run, keep the random ID and list the starting function in `allow-in`.

## Inside workflow code

`uuid.New` and `time.Now` anywhere in a workflow are non-deterministic, not only in an ID; this analyzer reports them only when they reach an ID field. For a child ID, the fix is an ID from the input or none at all. `workflow.Now` is replay-safe, and a child ID built from it changes per parent run just like the SDK's default (parent run ID plus a sequence number), so it is not reported for `ChildWorkflowOptions.WorkflowID`.

## Settings

| Key        | Default | Description |
|------------|---------|-------------|
| `enabled`  | `false` | Turn the analyzer on |
| `allow-in` | `[]`    | Regexps matched against the enclosing function name (`Func` or `Type.Method`); the rule is silent inside a match |

## Limitations

The analyzer skips what it can't follow, so a clean result is not proof:

- **Only locals assigned once are followed.** A parameter, a field, a package-level variable, a variable assigned more than once, whose address is taken or that a pointer-receiver method is called on (`t.UnmarshalJSON(b)`), and the result of a function call (`ID: newID()`) are not.
- **Only the listed wrappers are seen through.** A helper of your own or a `bytes`/`strings.Builder` is not followed.
- **Positional literals** (`client.StartWorkflowOptions{id, "queue"}`) are not read.
- **Other ID fields are out of scope**, including `client.ScheduleWorkflowAction.ID`: the schedule appends the scheduled time to it.
- **Other random sources** (`math/rand`, `crypto/rand`, other UUID packages) are not recognized.
