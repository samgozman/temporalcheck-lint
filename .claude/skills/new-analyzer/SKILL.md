---
name: new-analyzer
description: Scaffold a new Temporal analyzer in temporalcheck-lint by mirroring execargs, wiring it into plugin.go and its settings, extending the shared SDK stub with conformance assertions, and adding analysistest fixtures. Use when asked to add a new check, rule or analyzer to this plugin.
---

# New analyzer

Add a check to this plugin by mirroring the `execargs` analyzer. Read `CLAUDE.md`
first for the architecture, the alias gotcha and the design principles, and
`CONTRIBUTING.md` for the workflow. New analyzers follow the layout of
[golangci-plugin-template](https://github.com/samgozman/golangci-plugin-template);
this repo predates it, so the names differ (`execargs` here is `nowcall` there).

## 1. Ask first

Before writing code, settle anything the request doesn't already say:

1. **The rule.** What is flagged, the message, and the fix. Choose a short
   lower-case analyzer name (it becomes the package and settings key) and a tag
   for each diagnostic: the always-on check's own name (`duplicate`, `arity`)
   or the setting that turned it on (`require-complete`, `strict-types`).
2. **The scenarios.** What must be reported, and what looks similar but must
   not be. Each becomes a fixture package.
3. **The default.** A check that can't produce a false positive is on by
   default (`disabled` setting); a heuristic, a check that needs project
   conventions, or one where the bug depends on intent the code doesn't state
   (a fresh workflow ID may be on purpose) is opt-in (`enabled` setting). A
   stricter layer of an on-by-default check is its own opt-in setting. A clean
   run on real code with no matcher mistakes is not by itself enough to turn a
   check on by default; few sites may have been checked.
4. **New analyzer or sub-rule?** If the rule belongs to an existing analyzer's
   domain (another way to break what an existing analyzer already checks, as
   registration's require-complete extends its duplicate check), add
   it as an opt-in setting of that analyzer instead: see "Extending an existing
   analyzer" below.
5. **The reach.** Does the rule need to see another package (a callee's body, a
   workflow registered elsewhere)? Then it needs analysis facts (step 6).
6. **Real code.** If a real Temporal codebase is available, grep it for the
   pattern first, then run the analyzer on it (step 10). Real hits and real
   false positives decide the default. If the guards never fire there, prove
   them on a small scratch package against the real SDK instead.
7. **Test files.** Decide whether `_test.go` files are in scope. Test code
   often does on purpose what the rule flags (a fresh ID per run); skip them
   by file name if so, as searchattribute and workflowid do.

## 2. Mirror the package

Below, `<name>` is the new analyzer.

1. Create `temporalcheck/<name>/` with `<name>.go`, `check.go`, `<name>_test.go`,
   `<name>_internal_test.go`, `README.md` and `testdata/go.mod` (copy execargs's,
   changing the module name to `<name>fixtures`).
2. `<name>.go` holds `Settings` (plain values: `bool`, `string`, `[]string`,
   `map[string]string`), `NewAnalyzer(Settings) *analysis.Analyzer`, the
   `checker` that threads settings (no package-level mutable state), `run`, and
   call dispatch. `check.go` holds the matching logic. Compile a regexp setting
   once in `NewAnalyzer`; if it fails, keep the error and return it from `run`
   (as sensitiveargs does) so a bad pattern fails the lint run visibly.
3. Reuse the shared packages instead of copying:
   - `internal/nolint`: `nolint.Collect(pass.Fset, file)` once per file, then
     `info.Suppresses(pass.Fset, node)` on the node you report at, after you
     have confirmed it is a real match. golangci-lint knows the whole plugin as
     `temporalcheck`, so that is the name a directive uses.
   - `internal/temporalsdk`: package-path constants and the matchers (`Named`,
     `IsReceiver`, `IsWorkflowContext`, `Deref`). Resolve callees through
     `pass.TypesInfo.Uses` so aliased imports match. If the SDK package you
     match has no constant yet, add one there rather than a local copy.
   - `internal/workflowscope`: `IsWorkflowFunc`, `FuncBody`, `Walk` to find
     workflow code.
   - `internal/ctxflow`: `Walk` to learn which activity or child options are in
     force at each `Execute*` call (used by optionscontext and heartbeat).
   - Add a shared helper to `internal/` only when a second analyzer would
     otherwise copy it.
4. Never import the Temporal SDK. Match by package path through `go/types`.

## 3. Extend the SDK stub and the conformance check

Every SDK symbol the analyzer matches must exist in
`temporalcheck/internal/sdkstub/`, in the same shape as the real SDK
(`go doc` it from the module cache, or read the source):

- Option and config structs live in `sdkstub/internal` and are aliased out of
  the public package (`type ChildWorkflowOptions = internal.ChildWorkflowOptions`),
  as the SDK does. Matching a type: call `types.Unalias` and accept both the
  `internal` and the public path. Declaring the struct in the public stub
  package gives false-green tests.
- Interface methods sit on the interface the SDK declares them on (the worker
  `Register*` methods are on `ActivityRegistry`/`WorkflowRegistry`, embedded in
  `Registry` and `Worker`), so the receiver you match is the real one.
- Keep field order stable; some fixtures use positional literals.
- A dependency that isn't the SDK (e.g. `github.com/google/uuid`) gets its own
  stub module under `internal/` (see `internal/uuidstub`), with its own
  `require` and `replace` in the fixture module's `testdata/go.mod`. If the
  real package is in the SDK's module graph, conformance can assert it too.

Then add an assertion to `conformance/conformance.go` for each symbol (it must
compile against the SDK version pinned in `conformance/go.mod`), with a
comment naming the analyzer that relies on it. Use function values, method
expressions (`worker.ActivityRegistry.RegisterActivity`) and field references
(`_ = workflow.ActivityOptions{}.TaskQueue`); a method value on a nil
interface would panic if the package were ever initialized. Run
`make conformance`.

## 4. Wire it into the plugin

In `temporalcheck/plugin.go`:

1. Add `<Name>Settings` with pointer fields (`*bool`, `*string`) and kebab-case
   `json` tags, and add it to `Settings` as `json:"<name>"`.
2. Append `<name>.NewAnalyzer(...)` to `BuildAnalyzers`, passing each setting
   through `deref` with its default.

In `plugin_internal_test.go`, add the settings to `TestNew`, the name to the
expected list, and bump the count in `TestNew_Disabled`.

## 5. Fixtures

Under `temporalcheck/<name>/testdata/`, one package per scenario, with
`// want` regexps on the reported lines and generic names (`payments`,
`TransferActivities`, `RenewalWorkflow`). Always include:

- `flagged`: every shape that must be reported;
- `benign`: look-alikes that must not be;
- `disabled` (or the default-off case for an opt-in rule);
- `nolint` (a directive on the line silences only that line) and `nolintfile`
  (a directive before the package clause);
- edge cases from real code, rewritten generically.

Add a `Test<Name>_<Scenario>` per settings combination, each with a comment
stating the behaviour it pins.

Prove the negative fixtures: break one guard at a time (invert a condition,
drop a check), run `go test -count=1` (a cached pass hides the change), see a
test fail, restore. Order a negative case so the risky value comes last, where
it would win if the guard broke. A guard no mutation can catch is either
redundant (remove it) or missing a fixture (add one).

Aim for 100% coverage, but check before deleting a "defensive" branch to reach
it: some are live on odd but valid code (`fn.Pkg()` is nil for the method
expression `error.Error`). Keep those and add the fixture that reaches them.

## 6. Facts (cross-package rules only)

- Declare `FactTypes` on the analyzer. Fact structs need exported fields only
  (golangci-lint may gob-encode them), and positions as text
  (`dir/file.go:line`): a `token.Pos` from another package means nothing.
- Export object facts only for exported functions: nothing outside the package
  can call the others, and analysistest then expects a `// want
  Name:"<fact String()>"` on every fact in a root package. A package fact is
  expected as `// want package:"..."` at the top of the file.
- Every dependency is analyzed too, the SDK included. The SDK's own code is not
  user code: skip it (`temporalsdk.SDKModule`) when a fact describes what the
  user wrote.
- A conservative "unknown" verdict (from an interface or func-value call)
  spreads through facts from the standard library and third-party packages and
  can turn nearly everything unknown. Limit it, for example with a package fact
  marking the packages that import the SDK, and treat the SDK as a leaf.
- A fact on a function that only refers to another (a workflow naming an
  activity) is still a fact on that function, and analysistest expects a
  `// want` for it in every root fixture package.
- `--new-from-rev` hides a finding on an unchanged line whose cause changed in
  another package. Say so in the README.

## 7. Diagnostics under golangci-lint

- golangci-lint keeps one issue per line by default (`uniq-by-line`). Report
  one diagnostic per node, listing everything found there.
- It turns `Related` information into separate issues. Put the other location
  in the message instead (`at dir/file.go:12`).
- A `SuggestedFix` is applied by `--fix`. Two fixes inserting at the same
  position from different diagnostics conflict: merge them into one fix.
  Insert at the end of the line, past a trailing comment. Test fixes with
  `analysistest.RunWithSuggestedFixes` and a `.go.golden` file.

## 8. Extending an existing analyzer

For a sub-rule rather than a new analyzer:

- Add an opt-in field to the existing `Settings` (plugin key in kebab case) and
  put the rule in its own file (`registration/complete.go`).
- Add fixture packages prefixed with the rule name; leave the existing
  fixtures unchanged.
- Decide, and document, how the analyzer's `disabled` interacts with it.
- When you extract shared code from an existing analyzer into `internal/`, its
  existing fixtures must pass unchanged. Its `*_internal_test.go` may be
  updated to the new names, or keep thin wrappers; say which in the commit.
- To unit-test a shared `internal/` package that matches SDK functions,
  type-check a tiny source for the SDK package with `go/types` and give the
  code under test an importer that returns it (see
  `internal/ctxflow/ctxflow_internal_test.go`).

## 9. Docs

- `temporalcheck/<name>/README.md`: the rule, an example and its diagnostic,
  a settings table, and the limitations (what it skips).
- `README.md`: a line in "What it catches", the analyzer in the on-by-default
  or opt-in list (keep the opt-in count in the intro right), and its settings
  in the full configuration reference.
- `CLAUDE.md`: the analyzer list and count in "What this is".
- `CONTRIBUTING.md`: the layout tree.
- `.golangci.yml`: its settings, commented, as the self-lint config.
- `CHANGELOG.md`: an entry under `Unreleased`, with the false-positive guards.

## 10. Check

```bash
make cover-check   # 100% is the aim, 90% the floor
make vet
make tidy && git diff --exit-code go.mod go.sum
make conformance
make build && ./bin/custom-gcl cache clean && make run
```

If `make run` fails with `export data version ... is greater than maximum
supported version`, the local Go is newer than the pinned golangci-lint; run
`make build` and `make run` with `GOTOOLCHAIN` set to the Go version the pinned
golangci-lint supports.

To try the analyzer on another codebase without a custom golangci-lint build,
use a standalone driver in a scratch directory: a module requiring
`github.com/samgozman/temporalcheck-lint` with a `replace` to this checkout, and
a `main.go` calling
`singlechecker.Main(<name>.NewAnalyzer(<name>.Settings{...}))`. Build and run
it with the same `GOTOOLCHAIN`, from the other codebase's root: `<driver>
./...`. Print a skip reason per site behind a temporary debug flag if you need
to see why a site wasn't reported; remove it before committing. Run
`./bin/custom-gcl` (with a temp `--config`) for the final numbers, since
golangci-lint keeps one issue per line.

## Working in parallel

When several analyzers are built at once (one agent each), only one
coordinator edits the shared files: `plugin.go`, `plugin_internal_test.go`,
`internal/sdkstub`, `conformance/`, the root `README.md`, `CHANGELOG.md`,
`CLAUDE.md`, `CONTRIBUTING.md` and `.golangci.yml`. The others return those
changes as snippets.

Commit with the analyzer as the scope, `feat(<name>): ...`, and a body that
explains why and lists the false-positive guards.
