![temporalcheck-lint](docs/header.gif)

# temporalcheck-lint

[![CI](https://github.com/samgozman/temporalcheck-lint/actions/workflows/ci.yml/badge.svg)](https://github.com/samgozman/temporalcheck-lint/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/samgozman/temporalcheck-lint.svg)](https://pkg.go.dev/github.com/samgozman/temporalcheck-lint)
[![codecov](https://codecov.io/gh/samgozman/temporalcheck-lint/graph/badge.svg?token=IPqUqP1G9f)](https://codecov.io/gh/samgozman/temporalcheck-lint)

A [golangci-lint](https://golangci-lint.run) module plugin for static analysis of [Temporal](https://temporal.io) Go SDK code.

Temporal's APIs take targets and arguments as `interface{}`, erasing compile-time safety. This plugin recovers those checks statically, catching bugs that only surface at run time.

> Blog post: [Temporal Workflows in Golang: The Three Things That Bite in Production](https://gozman.space/blog/temporal-workflows-in-golang-the-three-things-that-bite-in-production)

It covers a few of the production pitfalls this linter is meant to catch.

## What it catches

```
workflow.go:14  ExecuteActivity: activity "Greet" expects 1 argument, got 0 (arity)
workflow.go:20  ExecuteActivity: arg 1 of "Greet" has type int, want string (strict-types)
workflow.go:26  WithActivityOptions: the returned context is discarded, so the options never apply (options-discard)
workflow.go:30  ActivityOptions sets no required timeout (required-timeout)
workflow.go:36  Get: the returned error from Future.Get is discarded (future-get)
workflow.go:42  activity "Charge" parameter 1 has dynamic type any; numbers lose precision past 2^53 (lossy-types)
workflow.go:48  activity "Stream" parameter 1 has type chan int; DataConverter cannot serialize a channel (unencodable)
workflow.go:54  NewContinueAsNewError: the continue-as-new error is discarded (continue-as-new)
workflow.go:60  ExecuteActivity: this ctx is configured with WithChildOptions, not WithActivityOptions (options-context)
worker.go:14   worker.Options: MaxConcurrentWorkflowTaskPollers must not be 1 -- the worker panics on start (worker-panic)
main.go:31     RegisterActivity: activity "Charge" is already registered on worker "w" by acts.Charge at cmd/main.go:24; the SDK panics at startup (duplicate)
main.go:35     RegisterWorkflow: workflow "Renewal" executes activity "Refund" (renewals/renewals.go:33) that is not registered on worker "w"; every execution fails with ActivityNotRegisteredError (require-complete)
handler.go:14  StartWorkflowOptions.ID is built from uuid.NewString (through id), so a retried start never deduplicates; derive the ID from the request (workflow-id)
workflow.go:88  activity "Charge" never calls activity.RecordHeartbeat, so the HeartbeatTimeout set at workflow.go:84 can't work as intended; heartbeat from the activity or drop the timeout (heartbeat)
workflow.go:70  mutates package-level variable counter from workflow code (global-mutation)
workflow.go:76  logging via log in workflow code double-logs on every replay (workflow-logger)
```

## Analyzers

Most analyzers are on by default and fire only on a concrete mistake, so they're
safe to run as-is. Six are opt-in because they're heuristic, stylistic, or depend on intent the code
doesn't state.

Several analyzers also carry their own settings that dial up how strictly they run —
for example, should `execargs` flag passing `[]*T` where `[]T` is expected (which the
`DataConverter` serializes identically), and should it check your test mocks too?
These stricter layers are **off by default** to keep the baseline false-positive-free,
but they catch real bugs and are **highly recommended** — turn them on once your repo
is clean (see the [full configuration reference](#install) and each analyzer's README).

### On by default

- **[`execargs`](temporalcheck/execargs)** — the core check. Verifies the argument
  count, and optionally the types, of `workflow.ExecuteActivity`,
  `workflow.ExecuteChildWorkflow` and `workflow.ExecuteLocalActivity` against the
  target function's real signature. Temporal passes arguments as `interface{}`, so a
  mismatch isn't a compile error — it panics the worker at run time. This is the main
  reason to run the plugin.
- **[`optionscontext`](temporalcheck/optionscontext)** — flags an
  `ExecuteActivity`/`ExecuteChildWorkflow` call whose context was built by a
  conflicting helper (e.g. `workflow.WithChildOptions` then `workflow.ExecuteActivity`),
  so the options it reads silently never apply. Like `execargs`, it catches a bug that
  otherwise only surfaces as a misbehaving or panicking worker in production.
- **[`optionsdiscard`](temporalcheck/optionsdiscard)** — flags
  `workflow.WithActivityOptions`, `workflow.WithLocalActivityOptions` and
  `workflow.WithChildOptions` calls whose returned context is discarded, so the
  options never take effect.
- **[`activitytimeout`](temporalcheck/activitytimeout)** — flags
  `workflow.ActivityOptions` / `workflow.LocalActivityOptions` literals with no
  `StartToCloseTimeout` or `ScheduleToCloseTimeout`, which Temporal rejects at run time.
- **[`futureget`](temporalcheck/futureget)** — flags a `Future.Get` (on
  `workflow.Future`, `workflow.ChildWorkflowFuture` or `converter.EncodedValue`) whose
  returned error is discarded, silently swallowing an activity or child-workflow failure.
- **[`continueasnew`](temporalcheck/continueasnew)** — flags a
  `workflow.NewContinueAsNewError` result that is discarded instead of returned, so the
  workflow silently ends instead of continuing as new.
- **[`lossynumber`](temporalcheck/lossynumber)** — flags `interface{}`/`any`,
  `map[string]any` and `[]any` activity/workflow parameters and returns: the JSON
  converter decodes numbers as `float64`, so an `int64` past 2^53 silently loses precision.
- **[`nonserializable`](temporalcheck/nonserializable)** — flags `chan` and `func`
  parameters and returns, which the `DataConverter` cannot serialize, so the call fails
  at run time.
- **[`workeroptions`](temporalcheck/workeroptions)** — flags `worker.Options` that set
  a `MaxConcurrentWorkflowTask*` field to `1`, which panics the worker on start.
- **[`workflowstate`](temporalcheck/workflowstate)** — flags mutation of a
  package-level variable from workflow code: shared state that breaks replay determinism
  and races across workflow executions.
- **[`registration`](temporalcheck/registration)** — flags an activity or workflow
  registered twice on the same worker, which panics the worker at startup. It keys on
  the name the SDK registers, so `a.Charge` and `b.Charge` collide, and so do a struct
  and one of its methods. It follows helpers that take the worker, across packages.

### Off by default (opt in)

- **[`sensitiveargs`](temporalcheck/sensitiveargs)** — flags activity/workflow
  parameters and exported struct fields whose name matches a sensitive-data pattern
  (`password`, `secret`, `token`, `ssn`, `cvv`, card numbers…). Temporal records every
  argument in durable workflow history, so this is a first line of defence for keeping
  secrets and PII out of that history. Off by default because it's a name heuristic; the
  pattern is configurable.
- **[`workflowlogger`](temporalcheck/workflowlogger)** — flags non-replay-aware logging
  (`log`, `log/slog`, `fmt.Print*` and zerolog) from workflow code, which re-emits on
  every replay; use `workflow.GetLogger(ctx)` instead. Off by default because some teams
  wire their own logging.
- **[`stringtarget`](temporalcheck/stringtarget)** — flags `Execute*` calls that name
  their target by its registered string instead of a function reference, which can't be
  checked statically and blinds `execargs`. Off by default; opt in to be nudged toward a
  checkable function reference.
- **[`registration`](temporalcheck/registration) `require-complete`** — flags a
  registered workflow that executes an activity or child workflow its worker never
  registers, so every run fails with `ActivityNotRegisteredError` while tests (whose
  environment registers activities itself) stay green. It follows workflows into the
  helpers they call, across packages, and offers a `--fix` that adds the missing
  `RegisterActivity` line. Off by default because it needs the whole program in view;
  don't run it filtered to new lines (see its README).
- **[`workflowid`](temporalcheck/workflowid)** — flags a `client.StartWorkflowOptions.ID`
  or `workflow.ChildWorkflowOptions.WorkflowID` built from a random or time-based uuid or `time.Now`
  (directly, through `.String()`/`fmt.Sprintf`/concatenation, or a local assigned once).
  Temporal deduplicates starts by workflow ID, so a retried start with such an ID runs
  the same work twice, and a child ID like that fails the parent's replay. Off by
  default because some starts want a fresh run every time; `allow-in` names the
  functions where that is intended. A date or hour bucket (`Format("2006-01-02")`,
  `Truncate(24 * time.Hour)`) is deliberate and not reported. Caveat: a workflow that
  keys external state (a cache, object storage) on its own workflow ID without the
  run ID picks up an old run's state when the same ID runs again; use `allow-in`
  there, or put the run ID in the external key.
- **[`heartbeat`](temporalcheck/heartbeat)** — flags a `workflow.ExecuteActivity` whose
  options set `HeartbeatTimeout` when the activity never calls `activity.RecordHeartbeat`,
  directly or through what it calls (across packages, through facts): the timeout then
  kills healthy long runs or never helps. Off by default because a heartbeat can come
  from where the code doesn't show it (a worker interceptor, an injected progress
  reporter) and one options struct is often shared by quick and long activities.
- **[`searchattribute`](temporalcheck/searchattribute)** — flags an *exported* workflow
  whose params struct carries a configured field (e.g. `UserID`) but whose body never
  upserts the mapped search attribute. You supply a field-alias → attribute map, so it
  enforces your own convention. Off by default because the mapping is project-specific;
  unexported `workflow.Context` functions are treated as helpers (not entrypoints), and a
  workflow that upserts through a source we can't read statically is left alone, both to
  avoid false positives.

Each analyzer's linked README has full details, settings, and examples.

### Recommended: make your repo checkable first

For the best results, enable `stringtarget` and fix what it reports — replace
string-named `workflow.ExecuteActivity("Greet", …)` targets with a direct function
reference (`workflow.ExecuteActivity(ctx, a.Greet, …)`). A function reference can be
resolved to a real signature, while a registered string can't, so this single change
unblocks `execargs` (and `lossynumber`, `nonserializable`, `sensitiveargs`, which all
resolve the target the same way) on every one of those call sites. Once the code is in
that shape, the rest of the plugin — and your other Go linters — can see far more.

### Known limitations

The analyzers are deliberately conservative — they skip what they can't resolve
statically rather than risk a false positive — so a clean result is not a proof of
correctness. In particular:

- **The determinism checks (`workflowstate`, `workflowlogger`) only inspect code
  written directly inside the workflow function** (including its nested closures, e.g.
  `workflow.Go` callbacks). They do **not** follow calls into helper functions: a
  workflow that delegates to `helper(ctx)` where `helper` logs or mutates a package
  variable is not flagged. Keep determinism-sensitive logic in the workflow function,
  or review helpers it calls by hand.
- **Cross-package checks need a whole-tree run.** `registration`'s `require-complete`
  reports at the worker's unchanged `RegisterWorkflow` line when a workflow package
  changes, so `--new-from-rev`/`--new-from-patch`/`new: true` hide it; a merge
  duplicate only exists in the merged result. Lint the default branch in full.
- **Dot-imported SDK calls are out of scope.** Every analyzer matches `pkg.Func(...)`
  selector calls; if you `import . "go.temporal.io/sdk/workflow"` and call
  `ExecuteActivity(...)` bare, nothing is flagged. Import the SDK normally (the
  idiomatic and recommended form) to get full coverage.

## Install

Module plugins are compiled into golangci-lint itself; see the [Module Plugin System docs](https://golangci-lint.run/docs/plugins/module-plugins/).

1. Add `.custom-gcl.yml` to your project:

   ```yaml
   version: v2.15.0
   name: custom-gcl
   destination: ./bin
   plugins:
     - module: github.com/samgozman/temporalcheck-lint
       import: github.com/samgozman/temporalcheck-lint/temporalcheck
       version: v0.3.1
   ```

2. Build the custom binary:

   ```bash
   golangci-lint custom   # produces ./bin/custom-gcl
   ```

3. Enable it in `.golangci.yml`. The minimal config — every on-by-default analyzer
   running with its defaults, opt-in ones off:

   ```yaml
   version: "2"

   linters:
     enable:
       - temporalcheck
     settings:
       custom:
         temporalcheck:
           type: module
           description: Static checks for Temporal Go SDK usage.
           original-url: github.com/samgozman/temporalcheck-lint
   ```

4. Run it:

   ```bash
   ./bin/custom-gcl run
   ```

<details>
<summary>Full configuration reference</summary>

golangci-lint exposes the plugin as **`temporalcheck`**, and each analyzer has its own
nested settings block. This shows the full surface with **every check turned on** — the
recommended strict setup. Drop a line to fall back to its default (the comment marks
which settings are off by default):

```yaml
version: "2"

linters:
  enable:
    - temporalcheck
  settings:
    custom:
      temporalcheck:
        type: module
        description: Static checks for Temporal Go SDK usage.
        original-url: github.com/samgozman/temporalcheck-lint
        settings:
          execargs:
            disabled: false              # turn the analyzer off without unwiring the plugin
            strict-types: true           # also verify argument types, not just the count (default false)
            strict-pointers: true        # flag T vs *T mismatches the converter hides (default false)
            strict-struct-shape: true    # flag a different struct passed where one is wanted (default false)
            strict-tests: true           # also check OnActivity/OnWorkflow mock matcher arity (default false)
          optionscontext:
            disabled: false              # flag Execute* using a context built by a conflicting With*Options
          optionsdiscard:
            disabled: false              # flag With*Options calls whose returned context is discarded
          activitytimeout:
            disabled: false              # flag ActivityOptions with no required timeout
            require-start-to-close: true # also require StartToCloseTimeout when only ScheduleToClose is set (default false)
          futureget:
            disabled: false              # flag a Future.Get whose returned error is discarded
          continueasnew:
            disabled: false              # flag a NewContinueAsNewError result that is discarded, not returned
          lossynumber:
            disabled: false              # flag any/map[string]any/[]any params that lose number precision
          nonserializable:
            disabled: false              # flag chan/func params the DataConverter cannot serialize
            empty-struct: true           # also flag a struct with no exported fields (encodes to {}) (default false)
          workeroptions:
            disabled: false              # flag worker.Options that panic the worker on start
            require-options: true        # also flag worker.New with no concurrency limits set (default false)
          workflowstate:
            disabled: false              # flag mutation of package-level vars from workflow code
          registration:
            disabled: false              # flag an activity/workflow registered twice on one worker
            require-complete: true       # also flag a registered workflow executing something the worker never registers (default false)
          workflowid:
            enabled: true                # flag workflow IDs built from a random uuid or time.Now, which defeat start deduplication (default false)
            allow-in:                    # regexps on the enclosing function name ("Func" or "Type.Method") where a fresh ID is intended
              - ^Scheduler\.Tick$
          heartbeat:
            enabled: true                # flag a HeartbeatTimeout on an activity that never heartbeats (default false)
          sensitiveargs:
            enabled: true                # flag params/fields whose name looks sensitive (PII/secrets) (default false)
            pattern: "(?i)cvv|pan|card.?number|password|secret|ssn|token"  # names matched (unanchored)
          workflowlogger:
            enabled: true                # flag non-replay-aware logging in workflow code (default false)
          stringtarget:
            enabled: true                # flag string-named Execute* targets (blinds execargs) (default false)
            strict-tests: true           # also flag string-named OnActivity/OnWorkflow targets (default false)
          searchattribute:
            enabled: true                # flag workflows that carry a mapped field but never upsert its search attribute (default false)
            attributes:                  # field-name alias -> required search-attribute name (matching is case/separator-insensitive)
              user_id: user_id           #   a UserID field must upsert the "user_id" attribute
              client_id: user_id         #   aliases: ClientID also satisfies "user_id"
```

</details>

## Editor integration

A custom golangci-lint binary works with your IDE just like the stock one. You
only have to point the IDE at *your* binary (`./bin/custom-gcl`) instead of the
one on your `PATH`. Build it first (see [Install](#install)), then configure the IDE.

<details>
<summary>JetBrains GoLand IDE</summary>

1. Open **Settings → Go → Linters**.
2. Tick **Execute 'golangci-lint run'** (and **'golangci-lint fmt'** if you
   want formatting too).
3. Set **Executable** to the absolute path of your custom binary, e.g.
   `/path/to/your/project/bin/custom-gcl`.
4. Tick **Use config** and point it at your `.golangci.yml`.
5. Click **OK**. `temporalcheck` now shows up in the linters list and its
   warnings appear inline in the editor and in the **Problems** view.

![GoLand linter settings](docs/goland-linter-settings.png)

</details>

## Suppressing with `//nolint`

Use the plugin name **`temporalcheck`** (not an analyzer name):

```go
// Suppress one call:
_ = workflow.ExecuteActivity(ctx, a.Greet) //nolint:temporalcheck // registered by name elsewhere

// Suppress an entire file (before the package clause):
//nolint:temporalcheck
package worker
```

A bare `//nolint` or `//nolint:all` works too. A directive naming only other linters (`//nolint:gocritic`) or an analyzer (`//nolint:futureget`) does not suppress this plugin; golangci-lint only logs `Found unknown linters in //nolint directives` for the latter. To disable an analyzer project-wide, use its `disabled` setting.

golangci-lint does the filtering, the same as for its built-in linters, so `nolintlint` with `allow-unused: false` reports a `//nolint:temporalcheck` that no longer covers a finding, and leaves alone one that does. (Before v0.3.1 the analyzers dropped suppressed findings themselves, so `nolintlint` called every such directive unused and `--fix` deleted it.)

A directive covers the same lines it does for any golangci-lint linter:

- **At the end of a line**, it covers that line only. In a call that spans lines, put it on the line the diagnostic points at (usually the call's first line). One on an argument line or after the closing paren does not silence the rest of the call.
- **Alone on the line above** a statement or declaration, at the same indentation, it covers the whole statement or declaration, every line of it.
- **Before the package clause**, it covers the file.

```go
// Covers the whole multi-line call:
//nolint:temporalcheck // legacy signature, fixed in the next release
_ = workflow.ExecuteActivity(ctx,
	a.Transfer,
	"id",
)
```

## Running in CI

CI is the same steps as local use: install upstream golangci-lint, build the
custom binary from `.custom-gcl.yml`, then lint with it. See the
[`custom` command docs](https://golangci-lint.run/docs/plugins/module-plugins/)
for details, and this repo's own [`.github/workflows/ci.yml`](.github/workflows/ci.yml)
for a working example:

```yaml
- name: Install golangci-lint
  run: |
    curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/HEAD/install.sh \
      | sh -s -- -b "$(go env GOPATH)/bin" v2.15.0

- name: Build the custom binary
  run: golangci-lint custom   # reads .custom-gcl.yml

- name: Lint
  run: ./bin/custom-gcl run
```

Keep the golangci-lint version pinned the same in `.custom-gcl.yml` and your CI.

### Go toolchain

Build and lint with the same Go toolchain. A custom binary can only load code
and a standard library no newer than the Go it was built with. Otherwise it
fails with `file requires newer Go version`, "the Go language version used to
build golangci-lint is lower than the targeted Go version", or a `typecheck`
error inside the standard library. A `golangci-lint` already on `PATH` was
built with whatever Go its installer had, which is how this usually happens.
So fetch golangci-lint at the version `.custom-gcl.yml` pins through `go run`,
which compiles it with your current Go and needs no global install:

```make
# golangci-lint version from .custom-gcl.yml; built by the same Go you lint with.
GCL_VERSION := $(shell awk '/^version:/ {print $$2}' .custom-gcl.yml)

bin/custom-gcl: .custom-gcl.yml go.mod
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GCL_VERSION) custom

.PHONY: lint
lint: bin/custom-gcl
	./bin/custom-gcl run
```

If your local Go is older than your `go.mod`, set
`GOTOOLCHAIN=go<go.mod version>+auto` (a full version such as `go1.25.0+auto`;
use the `toolchain` line if `go.mod` has one) for both the build and the run,
never for the build alone. A binary built with one Go and run against a newer
Go's standard library fails the same way. `go.mod` is a prerequisite so a Go
bump rebuilds the binary.

A golangci-lint release older than the Go running it can also fail to read its
export data (`export data version 5 is greater than maximum supported version 4`),
so keep the pinned golangci-lint version current.

After rebuilding, run `./bin/custom-gcl cache clean` before comparing results.

### First runs

golangci-lint caps the issues it prints (3 per identical message, 50 per linter by
default). To size a rollout, measure with the caps off:

```bash
./bin/custom-gcl run --max-same-issues=0 --max-issues-per-linter=0 ./...
```

### Whole-tree checks

`registration` `require-complete` (and the cross-package parts of `registration`
and `heartbeat`) work through analysis facts: a finding sits on an unchanged line
(a worker's `RegisterWorkflow`) when the cause is in another package. A pre-commit
hook with `--new-from-rev`/`--new-from-patch` or `new: true` misses it. Run the full
tree in CI, and keep the filtered run for fast local feedback only.

## Development

See [CONTRIBUTING.md](CONTRIBUTING.md). New analyzers follow the layout of
[golangci-plugin-template](https://github.com/samgozman/golangci-plugin-template):
one package per check, wired through a single `plugin.go`, with `analysistest`
fixtures per scenario.

## See also

- [golangci-plugin-template](https://github.com/samgozman/golangci-plugin-template) — a
  starter for golangci-lint module plugins, with the same layout and a
  `new-analyzer` skill for Claude Code.

## License

MIT. See [LICENSE](LICENSE).
