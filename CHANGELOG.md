# Changelog

All notable changes to this project are documented here.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.3.1] - 2026-12-21

### Added

- README: a `workflowid` caveat. A deterministic ID is wrong when the workflow keys
  external state (a cache, object storage) on its own workflow ID without the run ID,
  since a later run with the same ID picks up the old run's state; use `allow-in`
  there, or include the run ID in the external key.
- README: rollout notes. Build and run the custom binary with one Go toolchain
  (`GOTOOLCHAIN=go<go.mod version>+auto`, a `Makefile` snippet, and the errors a
  mismatch produces); measure first runs with `--max-same-issues=0
  --max-issues-per-linter=0`; `registration` `require-complete` and the other
  fact-based checks need a whole-tree run, which a `--new-from-rev` pre-commit hook
  does not give.

### Changed

- Build: golangci-lint is pinned to v2.15.0 (was v2.12.2) in `.custom-gcl.yml`, CI and
  the README snippets. v2.15.0 reads Go 1.27 export data, so the custom binary builds
  and runs under current Go without pinning an older toolchain.

### Fixed

- `//nolint:temporalcheck` works with `nolintlint`. The analyzers no longer drop
  suppressed findings themselves; they report every finding and golangci-lint's nolint
  processor filters by the plugin name, as for any linter. Before, golangci-lint never
  saw a suppressed finding, so `nolintlint` with `allow-unused: false` reported every
  `//nolint:temporalcheck` as unused and `--fix` deleted it, after which the finding
  came back. Which lines a directive covers is unchanged (golangci-lint's rule, which
  v0.3.0 already matched). `registration` `require-complete` still reads directives for
  one thing: its suggested fix leaves out what a silenced registration's workflow
  executes and rides on a diagnostic that is kept. Standalone runs outside
  golangci-lint (`singlechecker`, `analysistest`) now report `//nolint`ed findings.
- `workflowid`: a start ID built from a date or hour bucket is no longer reported.
  `Format`/`AppendFormat` with a constant layout that has no minute, second or
  fractional-second component (`"report-" + time.Now().Format("2006-01-02")`,
  `time.DateOnly`), and `Truncate`/`Round` to a constant duration of at least an hour
  (`time.Now().Truncate(24 * time.Hour)`), dedupe once per day or hour on purpose,
  like the calendar fields v0.3.0 already accepted. False-positive guards (kept
  reporting): the layout is classified by the `time` package itself (two times that
  differ only below the hour must format the same), so a literal digit Go reads as a
  minute or second verb counts as fine-grained; non-constant layouts and durations,
  sub-hour durations, `AppendFormat` onto a buffer that is itself random, and child
  workflow IDs (which must not change on replay) are still reported.

## [0.3.0] - 2026-12-19

### Added

- `registration` analyzer (on by default): flags an activity or workflow registered
  twice on the same worker, which makes the SDK panic at startup. Registrations are
  keyed on the name the SDK registers, not Go identity: a function or method registers
  its bare name (so two receiver types' `Charge` methods collide), a pointer to a
  struct registers each exported activity method (so a struct overlaps any of its
  method values), and `RegisterOptions.Name` renames a function or prefixes a struct's
  methods. Activities and workflows are separate registries. Registrations made by a
  helper that takes a `worker.Worker`/`worker.Registry` count against the caller's
  worker, across packages, through analysis facts. False-positive guards: a
  registration is only compared with earlier ones in the same or an enclosing block
  (sibling `if`/`else` and `switch` arms never are), `DisableAlreadyRegisteredCheck`
  is honored, and unresolvable targets or options, field-held workers and variables
  assigned more than one worker are skipped.
- `registration` `require-complete` setting (opt-in): flags a registered workflow that
  executes an activity or child workflow its worker never registers, which fails every
  run with `ActivityNotRegisteredError` while the test environment stays green. What a
  workflow executes is closed over the functions it calls, across packages, through
  analysis facts, and matched by the name the SDK looks up. One diagnostic per
  `RegisterWorkflow` lists every missing target with the line that executes it, and a
  suggested fix registers each one next to a registered sibling (same receiver type or
  same package qualifier). False-positive guards: executions routed to another task
  queue or namespace are skipped (inline, or whenever the package or an import sets
  `TaskQueue`, a child's `Namespace`, or calls `workflow.WithTaskQueue`/
  `WithWorkflowTaskQueue`; the SDK's own packages don't count), local activities given as a
  function are ignored, and a worker whose registrations aren't all in view (dynamic,
  unresolvable, escaping, not made by `worker.New`) is skipped for that kind.
- `workflowid` analyzer (opt-in): flags a `client.StartWorkflowOptions.ID` or
  `workflow.ChildWorkflowOptions.WorkflowID` built from `uuid.New`/`NewString`/
  `NewRandom`/`NewUUID`/`NewV6`/`NewV7` (also inside `uuid.Must`) or `time.Now`, and `workflow.Now` for a
  start ID: directly, through a method, `fmt`/`strconv`/input-keeping `strings`
  functions, a conversion, concatenation, or a local assigned once. Temporal
  deduplicates starts by ID, so a retried start runs the same work twice; a child ID
  like that differs on replay and fails the parent with a non-determinism error. Keyed
  literals and field assignments are both checked, also through embedding. False-positive
  guards: off by default; `allow-in` regexps silence whole functions for fan-outs that
  want a fresh run; `_test.go` files are skipped; in a start ID, a coarse calendar
  field (`Year`, `Month`, `Day`, `Hour`...) is a deliberate bucket and stops the walk; `workflow.Now`
  is replay-safe and not reported for child IDs; parameters, fields, package variables,
  reassigned or address-taken locals and function results are not followed.
- `heartbeat` analyzer (opt-in): flags a `workflow.ExecuteActivity` whose activity
  options set a non-zero `HeartbeatTimeout` when the executed activity never calls
  `activity.RecordHeartbeat`, directly or through the functions it calls, in its own
  package or others (analysis facts). The options are read through the
  options-to-context flow `optionscontext` tracks, now shared as `internal/ctxflow`.
  False-positive guards: anything the activity hands a context, func or interface
  value that can't be followed counts as "may heartbeat" (a standard-library callee
  only for a func or non-empty interface handed to it directly); asynchronous completion
  (`ErrResultPending`, a task token) is skipped; a timeout read from a parameter, or
  not shorter than the close timeout, is skipped.

### Changed

- `optionscontext`: a context reassigned anywhere in a loop body, or between a label
  and a `goto` to it, is now unknown throughout that span, since a later iteration
  sees the new value. An `ExecuteActivity` on it before the reassignment is no longer
  reported (it could be a false positive on later iterations).
- `optionscontext`: the SDK's single-field helpers (`workflow.WithWorkflowID`,
  `workflow.WithTaskQueue`, …) on a context it already tracks keep the options
  already there instead of making the context unknown, so a child-options context
  passed through `WithWorkflowID` to `ExecuteActivity` is now reported.

### Fixed

- `//nolint:temporalcheck` now covers the same lines as golangci-lint's own handling of
  a directive: its own line, or, alone on the line above a statement or declaration at
  the same indentation, all of that node. Before, a directive on any line a call spanned
  (an argument line, the closing paren) silenced every diagnostic for the whole call,
  and a directive on a call's first line also silenced diagnostics reported on a later
  line (`execargs` type mismatches, and the target checks of `stringtarget`,
  `lossynumber`, `nonserializable` and `sensitiveargs`). Because the analyzers suppress before golangci-lint sees a
  diagnostic, those findings were lost even though golangci-lint would have kept them.
  A directive placed after a multi-line call's closing paren no longer silences it; move
  it to the call's first line or to its own line above the statement.

## [0.2.0] - 2026-08-17

### Added

- `searchattribute` analyzer (opt-in): flags an exported workflow entrypoint whose
  params struct carries a configured field but whose body never upserts the mapped
  search attribute. The field-alias → attribute-name mapping is supplied via the
  `attributes` setting, so it enforces a project's own convention; field matching
  is case- and separator-insensitive and several aliases may map to one attribute.
  Only exported functions are treated as entrypoints — unexported `workflow.Context`
  functions are workflow helpers, not registered workflows — `_test.go` files are
  skipped, and a workflow that upserts through a source that can't be read statically
  (a prebuilt map, a spread slice, or a key held in a variable) is left alone, all to
  keep the check false-positive-safe.

## [0.1.0] - 2026-06-24

Initial proof of concept.

- `execargs` analyzer: checks that the arguments passed to
  `workflow.ExecuteActivity`, `workflow.ExecuteLocalActivity`,
  `workflow.ExecuteChildWorkflow`, `workflow.NewContinueAsNewError` and the
  `client.Client` methods `ExecuteWorkflow` and `SignalWithStartWorkflow` match the
  target function's real signature. The target's argument index differs per entry
  point — second for the `workflow.*` calls, third for `ExecuteWorkflow`, sixth for
  `SignalWithStartWorkflow` — and the client methods are matched by receiver.
  - **Arity** — the number of arguments matches what the target expects, after
    skipping the framework-injected leading parameter (`context.Context` for
    activities, `workflow.Context` for child workflows).
  - **Types** — each argument is assignable to its parameter (opt-in via the
    `strict-types` setting; arity is always checked).
  - Value-vs-pointer mismatches (`T`/`*T` and `[]T`/`[]*T`) are treated as
    compatible by default, matching Temporal's `DataConverter`; opt into flagging
    them with `strict-pointers`.
  - **Struct shape** — opt-in `strict-struct-shape` flags passing one struct type
    where a different struct is wanted. The `DataConverter` serializes by field
    name (JSON-tag aware), so distinct structs can round-trip; the message names
    the fields that silently drop or stay unset. A shared field with an
    incompatible type, or no shared fields at all, is reported as a `strict-types`
    error.
  - Each diagnostic is tagged with the source that produced it: `(arity)`,
    `(strict-types)`, `(strict-pointers)`, or `(strict-struct-shape)`. The three type
    checks are independent opt-ins; arity is always on.
  - Settings are grouped per analyzer under an `execargs:` block, leaving room
    for future analyzers to carry their own settings.
  - Variadic targets, package-level function activities and aliased imports of
    the workflow package are supported; string-registered targets and spread
    (`args...`) calls are intentionally skipped.
  - **Test mocks** — opt-in `strict-tests` extends the arity check to Temporal's
    `testsuite` mock setups, `(*testsuite.TestWorkflowEnvironment).OnActivity` and
    `.OnWorkflow`. Unlike `Execute*`, the matchers must cover **every** declared
    parameter — including the injected context — so the expected count differs by
    one; only arity is checked, since the matchers (`mock.Anything`,
    `mock.MatchedBy`) are opaque. Diagnostics are tagged `(strict-tests)`;
    string-named, spread, and variadic targets are skipped.
- `stringtarget` analyzer (opt-in, off by default): flags
  `workflow.ExecuteActivity`, `workflow.ExecuteLocalActivity`,
  `workflow.ExecuteChildWorkflow`, `workflow.NewContinueAsNewError` and the
  `client.Client` methods `ExecuteWorkflow` and `SignalWithStartWorkflow` calls
  whose target is named by **string** (a literal, a string variable, or a named
  string type) instead of a function reference. A string target can't be resolved to a signature, so it escapes
  `execargs`; this check surfaces those call sites so they can be refactored to a
  function reference that `execargs` *can* verify. Diagnostics are tagged
  `(string-target)`; enable via the `stringtarget.enabled` setting.
  - **Test mocks** — opt-in `strict-tests` extends the check to
    `(*testsuite.TestWorkflowEnvironment).OnActivity` and `.OnWorkflow` setups
    whose target is named by string. It is a layer on top of the production check,
    gated by `enabled` (the master switch): with `enabled` off the analyzer is
    silent regardless of `strict-tests`. Diagnostics are tagged `(strict-tests)`.
- `optionsdiscard` analyzer (on by default): flags
  `workflow.WithActivityOptions`, `workflow.WithLocalActivityOptions` and
  `workflow.WithChildOptions` calls whose returned context is **discarded** — used
  as a bare expression statement or assigned to `_`. Those functions return a new
  context carrying the options rather than mutating the one passed in, so a
  forgotten `ctx =` means the options silently never apply and the call fails at
  run time. Pure AST + types and near-zero false positives, so it runs by default
  (errcheck-style); diagnostics are tagged `(options-discard)`. Turn it off via
  the `optionsdiscard.disabled` setting.
- `activitytimeout` analyzer (on by default): inspects `workflow.ActivityOptions`
  and `workflow.LocalActivityOptions` composite literals and flags any that set
  fields but neither required timeout — `StartToCloseTimeout` nor
  `ScheduleToCloseTimeout`. Temporal requires at least one of the two, so an
  activity configured without either is rejected at run time. Pure AST + types and
  near-zero false positives, so it runs by default (errcheck-style); diagnostics
  are tagged `(required-timeout)`. Presence of the key satisfies the check (the
  value isn't evaluated); empty `{}` literals (typically populated field-by-field
  afterwards) and positional literals are intentionally skipped. Turn it off via
  the `activitytimeout.disabled` setting.
  - **require-start-to-close** (opt-in via `activitytimeout.require-start-to-close`):
    also flags a literal that sets `ScheduleToCloseTimeout` but not
    `StartToCloseTimeout`. Such a literal is accepted at run time, but
    `ScheduleToCloseTimeout` bounds only the whole activity across retries — a single
    attempt is left unbounded — so the recommended practice is to also bound each
    attempt with `StartToCloseTimeout`. Setting `StartToCloseTimeout` (alone or with
    `ScheduleToCloseTimeout`) satisfies it. Off by default since
    schedule-to-close-only is a legitimate choice. Tagged `(require-start-to-close)`.
- `futureget` analyzer (on by default): flags a `.Get` call on a
  `workflow.Future`, `workflow.ChildWorkflowFuture` or `converter.EncodedValue`
  whose returned **error is discarded** — used as a bare expression statement or
  assigned to `_`. That error reports a failed activity, a failed child workflow
  or a decode error; dropping it silently swallows the failure (errcheck scoped to
  Temporal's result types). By construction it cannot fire on fire-and-forget,
  which never calls `.Get`. Matching is on the receiver's static type, so a user
  type that merely embeds `Future` is conservatively skipped. Pure AST + types and
  near-zero false positives, so it runs by default (errcheck-style); diagnostics
  are tagged `(future-get)`. Turn it off via the `futureget.disabled` setting.
- `lossynumber` analyzer (on by default): flags `interface{}`/`any`,
  `map[string]any` and `[]any` appearing as a top-level **parameter or return
  type** of an activity or workflow. Temporal's default `DataConverter` is JSON,
  and `encoding/json` decodes every number into a `float64` when the destination
  is the empty interface — so an `int64` past 2^53 round-trips with silent
  precision loss. The analyzer resolves the function referenced by each
  `workflow.ExecuteActivity`/`ExecuteLocalActivity`/`ExecuteChildWorkflow`/
  `NewContinueAsNewError` and `client.ExecuteWorkflow`/`SignalWithStartWorkflow`
  call to its real signature, skips the injected leading
  context and the trailing `error`, and reports any remaining parameter or return
  whose type is one of those lossy forms (a named empty interface counts; a
  non-empty interface such as `error` does not). The check is intentionally
  shallow — a struct that merely contains an `any` field is not flagged — so it
  stays false-positive-free; string-registered targets are skipped. Pure AST +
  types, so it runs by default; diagnostics are tagged `(lossy-types)`. Turn it
  off via the `lossynumber.disabled` setting (e.g. for a custom converter that
  preserves integer precision).
- `nonserializable` analyzer: flags types appearing as a top-level **parameter or
  return type** of an activity or workflow that Temporal's `DataConverter` cannot
  serialize. Sibling of `lossynumber` — same target resolution
  (`workflow.ExecuteActivity`/`ExecuteLocalActivity`/`ExecuteChildWorkflow`/
  `NewContinueAsNewError` and `client.ExecuteWorkflow`/`SignalWithStartWorkflow`) and
  the same shallow, top-level type predicate, but for types that *can't encode at
  all* rather than ones that decode lossily. Two checks:
  - **`chan` / `func`** (on by default): `encoding/json` returns an "unsupported
    type" error for both, so such a parameter or result can never round-trip — always
    a bug, nothing to opt into. A named channel/function type counts; a variadic
    `...chan T` is checked as `chan T`. Diagnostics are tagged `(unencodable)`.
  - **Struct with no exported fields** (opt-in via `empty-struct`): JSON marshals
    only exported fields, so such a struct encodes to `{}` and its data is silently
    dropped. A type implementing `json.Marshaler` controls its own encoding and is
    excluded; a fieldless `struct{}` carries no data and is not flagged. Diagnostics
    are tagged `(empty-struct)`. Opt-in because the `json.Marshaler` exclusion makes
    it less clear-cut than the always-on `chan`/`func` check.

  Deliberately shallow — a struct that merely contains a `chan` field, or a
  `[]chan`, is not flagged — so it stays false-positive-free; string-registered
  targets are skipped. Turn the analyzer off entirely via the
  `nonserializable.disabled` setting.
- `continueasnew` analyzer (on by default): flags a
  `workflow.NewContinueAsNewError` result that is **discarded** — used as a bare
  expression statement or assigned to `_` — instead of being returned. Returning
  that error is the only thing that makes a workflow continue as new; a dropped
  result means the workflow silently ends instead. Pure AST + types and near-zero
  false positives, so it runs by default (errcheck-style); diagnostics are tagged
  `(continue-as-new)`. Only the unambiguous discards are flagged — a result
  assigned to a named variable is left alone, since a `return err` may follow and
  proving otherwise would need data-flow analysis. Turn it off via the
  `continueasnew.disabled` setting.
- `sensitiveargs` analyzer (opt-in): flags an activity/workflow **parameter whose
  name** — or, for a struct parameter, an **exported field whose name** — matches a
  configurable regular expression, since Temporal records arguments in durable
  workflow history. Same target resolution as the sibling analyzers
  (`workflow.ExecuteActivity`/`ExecuteLocalActivity`/`ExecuteChildWorkflow`/
  `NewContinueAsNewError` and `client.ExecuteWorkflow`/`SignalWithStartWorkflow`).
  The default pattern is `(?i)cvv|pan|card.?number|password|secret|ssn|token`,
  overridable via the `sensitiveargs.pattern` setting. A name heuristic, so it is
  off by default (enable with `sensitiveargs.enabled`) — a useful first line of
  defence for keeping secrets and PII out of history. Top level only: it does not
  descend into nested structs, slices or maps, and only exported struct fields are
  considered (unexported fields are never serialized); it checks parameters, not
  return values, and skips string-registered targets. Diagnostics are tagged
  `(sensitive)`.
- `optionscontext` analyzer (on by default): flags a `workflow.ExecuteActivity` /
  `ExecuteLocalActivity` / `ExecuteChildWorkflow` call whose context was configured
  with the **wrong** options helper in the same function — e.g. `ctx =
  workflow.WithChildOptions(ctx, cwo)` followed by `workflow.ExecuteActivity(ctx,
  …)`, which compiles but applies child-workflow options to an activity call. The
  three helpers (`WithActivityOptions` / `WithLocalActivityOptions` /
  `WithChildOptions`) each write a distinct context key that the matching `Execute*`
  reads back, so crossing them means the options silently never apply. Intra-procedural
  and AST + types only: it tracks the option kinds applied to each context variable
  along its visible derivation chain and fires only on a **seen contradiction** — a
  conflicting helper with no matching one in sight — never on absence. It bails to
  "unknown" (reports nothing) whenever it loses sight of the full story: a bare
  function parameter, an opaque reassignment, a closure capture, or a branch-dependent
  value. Diagnostics are tagged `(options-context)`. Turn it off via the
  `optionscontext.disabled` setting.
- `workeroptions` analyzer: inspects `worker.Options` composite literals.
  - **worker-panic** (on by default): flags a literal that sets
    `MaxConcurrentWorkflowTaskExecutionSize` or `MaxConcurrentWorkflowTaskPollers`
    to a constant `1`. Temporal documents that those pollers alternate between
    sticky and non-sticky queues, so a single one deadlocks the worker, which
    panics on start. The diagnostic anchors on the offending value; a non-constant
    value (e.g. `cfg.Pollers`) is skipped, and the activity counterparts carry no
    such restriction. Tagged `(worker-panic)`.
  - **require-options** (opt-in via `workeroptions.require-options`): flags a
    `worker.New(c, q, worker.Options{…})` whose options literal sets none of the
    five concurrency limits (`MaxConcurrentActivityExecutionSize`,
    `MaxConcurrentWorkflowTaskExecutionSize`, `MaxConcurrentActivityTaskPollers`,
    `MaxConcurrentWorkflowTaskPollers`, `MaxConcurrentLocalActivityExecutionSize`),
    so the worker runs on the SDK defaults (1k executions, 100k/s) that can
    overload a self-hosted cluster. Any one of the five (regardless of value)
    satisfies it; only the literal passed directly to `worker.New` is inspected (a
    variable argument is skipped). Tagged `(require-options)`.
  - Turn the analyzer off entirely (both rules) via `workeroptions.disabled`.
- `workflowstate` analyzer (on by default): flags mutation of a **package-level
  variable** from workflow code — an assignment, `++`/`--`, or compound assignment
  whose root object resolves (through field, index, pointer or parenthesis) to a
  variable declared at package scope, in this package or another. Shared mutable
  state breaks replay determinism and races across the concurrent workflow
  executions a worker runs, so it is essentially never legitimate. This is the
  gap Temporal's own `workflowcheck` documents it does not cover ("this will not
  catch all cases of non-determinism such as global var mutation"). Workflow code
  is any function whose first parameter is `workflow.Context`, including the
  closures nested in it (`workflow.Go` coroutines, `Await` conditions, `Selector`
  callbacks). The **idiomatic capture-and-mutate of a local** from such a closure
  — the SDK's documented way to move data between deterministic coroutines — is
  deliberately **not** flagged: the discriminator is the variable's scope
  (package-level fires; a local, parameter or receiver does not), and a target
  whose root cannot be resolved to a plain variable is skipped rather than
  guessed at. Tagged `(global-mutation)`; turn it off via
  `workflowstate.disabled`.
- `workflowlogger` analyzer (**opt-in**, off by default): flags standard-library
  and zerolog logging calls made from workflow code, where they double-log on every
  replay and are not replay-aware. Temporal replays workflow code against recorded
  history, so a direct logging call re-emits its line on each replay; the SDK's
  `workflow.GetLogger(ctx)` is wired into the replay machinery and suppresses
  duplicate output, which is why workflow code should log only through it. Matched
  calls: the `log` package print/`Fatal`/`Panic` family (functions and
  `*log.Logger` methods), the `log/slog` output functions and `*slog.Logger`
  methods, `fmt.Print`/`Printf`/`Println`, `fmt.Fprint`/`Fprintf`/`Fprintln` **when
  the writer is `os.Stdout`/`os.Stderr`** (a write to a buffer is not logging and is
  skipped), and `zerolog` logging chains such as `log.Info().Msg(...)` (matched by
  import path, reported once at the chain's outermost call; package-level
  constructors like `zerolog.New` are excluded). Workflow code is any function whose
  first parameter is `workflow.Context`, including the closures nested in it;
  activities (`context.Context`) are deliberately untouched, since they do not
  replay. Off by default because some teams deliberately wire their own logging.
  Tagged `(workflow-logger)`; turn it on via `workflowlogger.enabled`.
- Hermetic, offline `analysistest` fixtures: `testdata/` is a self-contained
  module that resolves `go.temporal.io/sdk` via a local stub, so it resolves in
  IDEs without pulling the real SDK.
- `conformance/` module: a compile-time contract test that builds against the
  real Temporal SDK in CI, catching any drift between the stub and the SDK's
  `Execute*`, `workflow.NewContinueAsNewError`, `client.ExecuteWorkflow`,
  `client.SignalWithStartWorkflow`, `testsuite` `OnActivity`/`OnWorkflow`,
  `With*Options`, `Future`/`ChildWorkflowFuture`/`EncodedValue` `.Get`,
  `worker.New`/`worker.Options`, and the `workflow.Go`/`Await`/`NewSelector`/
  `Selector` coroutine entry points signatures.

[Unreleased]: https://github.com/samgozman/temporalcheck-lint/compare/v0.3.1...HEAD
[0.3.1]: https://github.com/samgozman/temporalcheck-lint/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/samgozman/temporalcheck-lint/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/samgozman/temporalcheck-lint/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/samgozman/temporalcheck-lint/releases/tag/v0.1.0
