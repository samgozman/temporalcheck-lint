package registration

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"sort"
	"strings"

	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/temporalsdk"
	"golang.org/x/tools/go/analysis"
)

// execKind separates what a workflow executes: an activity must be registered
// as an activity, a child workflow as a workflow.
type execKind int

const (
	execActivity execKind = iota
	execChild
)

// execInfo is one activity or child workflow a function executes, directly or
// through the helpers it calls.
type execInfo struct {
	Kind  execKind
	Name  string // the name the SDK resolves the target to
	Where string // "dir/file.go:line" of the Execute* call
	// RecvKey and PkgPath identify the target for a suggested fix: the named
	// receiver type of a method ("pkg/path.Type"), or the package of a function.
	RecvKey string
	PkgPath string
}

// execFact lists everything an exported function executes, closed over the
// functions it calls, in this package and others.
type execFact struct {
	Execs []execInfo
}

func (*execFact) AFact() {}

func (f *execFact) String() string {
	return fmt.Sprintf("executes %d target(s)", len(f.Execs))
}

// queueFact marks a package that routes activities or child workflows: it sets
// TaskQueue (or a child's Namespace) on their options, or calls
// workflow.WithTaskQueue or WithWorkflowTaskQueue. An execution whose options we can't see might then run on another
// worker, so it can't be held against this one.
type queueFact struct {
	Activity bool
	Child    bool
}

func (*queueFact) AFact() {}

func (f *queueFact) String() string {
	return fmt.Sprintf("sets TaskQueue (activity %t, child %t)", f.Activity, f.Child)
}

// executeFuncs maps the workflow.Execute* functions to what they execute. A
// local activity runs in the workflow's own process and needs no registration
// unless it is executed by name, so ExecuteLocalActivity counts only then.
var executeFuncs = map[string]execKind{
	"ExecuteActivity":      execActivity,
	"ExecuteLocalActivity": execActivity,
	"ExecuteChildWorkflow": execChild,
}

// withOptions maps each execution kind to the helper that sets its options.
var withOptions = map[execKind]string{
	execActivity: "WithActivityOptions",
	execChild:    "WithChildOptions",
}

// withQueue maps each execution kind to the helper that sets only its task
// queue on a context.
var withQueue = map[execKind]string{
	execActivity: "WithTaskQueue",
	execChild:    "WithWorkflowTaskQueue",
}

// computeExecs works out, for every function declared in this package, what it
// executes, and exports that as a fact for the exported ones.
func (p *pkgState) computeExecs() {
	// The SDK builds options with a TaskQueue internally; that never routes a
	// user's execution, so the SDK's own packages don't count.
	if !strings.HasPrefix(p.pass.Pkg.Path(), temporalsdk.SDKModule+"/") {
		p.queues = p.taskQueues()
	}
	if p.queues.Activity || p.queues.Child {
		p.pass.ExportPackageFact(&queueFact{Activity: p.queues.Activity, Child: p.queues.Child})
	}
	for _, f := range p.pass.AllPackageFacts() {
		if q, ok := f.Fact.(*queueFact); ok {
			p.queues.Activity = p.queues.Activity || q.Activity
			p.queues.Child = p.queues.Child || q.Child
		}
	}

	direct := map[*types.Func][]execInfo{}
	callees := map[*types.Func][]*types.Func{}
	for fn, fd := range p.funcs {
		if fd.Body == nil {
			continue
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if k, local, ok := p.executeCall(call); ok {
				if e, ok := p.execution(call, k, local); ok {
					direct[fn] = append(direct[fn], e)
				}
				return true
			}
			if callee := staticCallee(p.pass, call); callee != nil {
				callees[fn] = append(callees[fn], callee)
			}
			return true
		})
	}

	// Close over same-package calls by iterating to a fixpoint (recursion and
	// call cycles included); calls into other packages read their facts.
	p.closure = map[*types.Func]map[execInfo]bool{}
	for fn := range p.funcs {
		set := map[execInfo]bool{}
		for _, e := range direct[fn] {
			set[e] = true
		}
		for _, c := range callees[fn] {
			if c.Pkg() != p.pass.Pkg {
				var fact execFact
				if p.pass.ImportObjectFact(c, &fact) {
					for _, e := range fact.Execs {
						// The callee runs on a context this package may have
						// routed to another queue. Inline options that set no
						// queue keep the context's, so nothing in the callee
						// pins an execution to this worker.
						if p.routes(e.Kind) {
							continue
						}
						set[e] = true
					}
				}
			}
		}
		p.closure[fn] = set
	}
	for changed := true; changed; {
		changed = false
		for fn := range p.funcs {
			for _, c := range callees[fn] {
				for e := range p.closure[c] {
					if !p.closure[fn][e] {
						p.closure[fn][e] = true
						changed = true
					}
				}
			}
		}
	}

	for fn := range p.funcs {
		if execs := p.execsOf(fn); fn.Exported() && len(execs) > 0 {
			p.pass.ExportObjectFact(fn, &execFact{Execs: execs})
		}
	}
}

// execsOf returns what a workflow executes: from this package's closure, or
// from its fact.
func (p *pkgState) execsOf(fn *types.Func) []execInfo {
	if fn.Pkg() != p.pass.Pkg {
		var fact execFact
		p.pass.ImportObjectFact(fn, &fact)
		return fact.Execs
	}
	out := make([]execInfo, 0, len(p.closure[fn]))
	for e := range p.closure[fn] {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Where != out[j].Where {
			return out[i].Where < out[j].Where
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// routes reports whether this package, or one it imports, may give options of
// this kind a TaskQueue.
func (p *pkgState) routes(k execKind) bool {
	if k == execChild {
		return p.queues.Child
	}
	return p.queues.Activity
}

// executeCall reports whether call is a workflow.Execute* function, what it
// executes, and whether it runs a local activity.
func (p *pkgState) executeCall(call *ast.CallExpr) (execKind, bool, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return 0, false, false
	}
	fn, ok := p.pass.TypesInfo.Uses[sel.Sel].(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != temporalsdk.WorkflowPkg {
		return 0, false, false
	}
	k, ok := executeFuncs[fn.Name()]
	return k, fn.Name() == "ExecuteLocalActivity", ok
}

// execution resolves one Execute* call. ok is false when the target can't be
// named statically, when it is a local activity given as a function, or when
// it may run on another task queue. Skipping one execution never reports
// anything wrong about another, so these are dropped one by one.
func (p *pkgState) execution(call *ast.CallExpr, k execKind, local bool) (execInfo, bool) {
	// A type-checked Execute* call always has the context and the target.
	target := ast.Unparen(call.Args[1])
	e := execInfo{Kind: k, Where: p.where(call.Pos())}
	if fn := funcObj(p.pass, target); fn != nil {
		if local {
			return execInfo{}, false
		}
		e.Name = fn.Name()
		e.RecvKey, e.PkgPath = fixKey(fn)
	} else if tv := p.pass.TypesInfo.Types[target]; tv.Value != nil && tv.Value.Kind() == constant.String {
		e.Name = constant.StringVal(tv.Value)
	} else {
		return execInfo{}, false
	}

	if local {
		return e, true // local activity options carry no task queue
	}
	if p.inlineRoutes(call.Args[0], k) {
		return execInfo{}, false
	}
	return e, !p.routes(k)
}

// inlineRoutes reports whether the context argument is an inline
// workflow.With*Options call over a literal that sets a queue, or an inline
// workflow.WithTaskQueue/WithWorkflowTaskQueue. An inline literal that sets
// no queue keeps the one already on the context (the SDK only overwrites a
// non-empty TaskQueue), so it decides nothing.
func (p *pkgState) inlineRoutes(ctx ast.Expr, k execKind) bool {
	if lit := p.inlineLiteral(ctx, k); lit != nil && setsQueue(p.pass, lit) {
		return true
	}
	return p.inlineQueueCall(ctx, k) != nil
}

// inlineQueueCall returns ctx when it is a workflow.WithTaskQueue (activities)
// or WithWorkflowTaskQueue (child workflows) call, or nil.
func (p *pkgState) inlineQueueCall(ctx ast.Expr, k execKind) *ast.CallExpr {
	call, ok := ast.Unparen(ctx).(*ast.CallExpr)
	if !ok || p.workflowFunc(call) != withQueue[k] {
		return nil
	}
	return call
}

// workflowFunc names the go.temporal.io/sdk/workflow function call calls, or
// returns "".
func (p *pkgState) workflowFunc(call *ast.CallExpr) string {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	fn, ok := p.pass.TypesInfo.Uses[sel.Sel].(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != temporalsdk.WorkflowPkg {
		return ""
	}
	return fn.Name()
}

// inlineLiteral returns the options literal of an inline
// workflow.With*Options(ctx, T{...}) context argument, or nil.
func (p *pkgState) inlineLiteral(ctx ast.Expr, k execKind) *ast.CompositeLit {
	call, ok := ast.Unparen(ctx).(*ast.CallExpr)
	if !ok || len(call.Args) != 2 || p.workflowFunc(call) != withOptions[k] {
		return nil
	}
	lit, _ := ast.Unparen(call.Args[1]).(*ast.CompositeLit)
	return lit
}

// taskQueues reports which kinds this package routes: a TaskQueue (or a
// child's Namespace) in an options literal or assigned to the field, or a
// workflow.WithTaskQueue/WithWorkflowTaskQueue call. One written inline in the
// context argument of an Execute* call is left out: that call is decided from
// it, and it reaches no other call.
func (p *pkgState) taskQueues() queueFact {
	var q queueFact
	inline := p.inlineRouting()
	mark := func(t types.Type) {
		switch optionsKind(t) {
		case "ActivityOptions":
			q.Activity = true
		case "ChildWorkflowOptions":
			q.Child = true
		}
	}
	for _, file := range p.pass.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.CompositeLit:
				if !inline[node] && setsQueue(p.pass, node) {
					mark(p.pass.TypesInfo.TypeOf(node))
				}
			case *ast.CallExpr:
				if !inline[node] {
					switch p.workflowFunc(node) {
					case withQueue[execActivity]:
						q.Activity = true
					case withQueue[execChild]:
						q.Child = true
					}
				}
			case *ast.AssignStmt:
				for _, lhs := range node.Lhs {
					sel, ok := lhs.(*ast.SelectorExpr)
					if !ok {
						continue
					}
					switch kind := optionsKind(p.pass.TypesInfo.TypeOf(sel.X)); {
					case sel.Sel.Name == "TaskQueue",
						sel.Sel.Name == "Namespace" && kind == "ChildWorkflowOptions":
						mark(p.pass.TypesInfo.TypeOf(sel.X))
					}
				}
			}
			return true
		})
	}
	return q
}

// inlineRouting collects what is written inline in an Execute* call's context
// argument: the literal of workflow.With*Options(ctx, T{...}), or the
// workflow.WithTaskQueue/WithWorkflowTaskQueue call itself.
func (p *pkgState) inlineRouting() map[ast.Node]bool {
	out := map[ast.Node]bool{}
	for _, file := range p.pass.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if k, local, ok := p.executeCall(call); ok && !local {
				if lit := p.inlineLiteral(call.Args[0], k); lit != nil {
					out[lit] = true
				}
				if qc := p.inlineQueueCall(call.Args[0], k); qc != nil {
					out[qc] = true
				}
			}
			return true
		})
	}
	return out
}

// optionsKind names the SDK options struct t is (through a pointer and the
// workflow-to-internal alias), or "" for any other type.
func optionsKind(t types.Type) string {
	t = types.Unalias(temporalsdk.Deref(t))
	for _, name := range []string{"ActivityOptions", "ChildWorkflowOptions"} {
		if temporalsdk.Named(t, temporalsdk.InternalPkg, name) {
			return name
		}
	}
	return ""
}

// setsQueue reports whether an options literal sets TaskQueue, or a child's
// Namespace (served by that namespace's workers), to anything but the
// constant empty string.
func setsQueue(pass *analysis.Pass, lit *ast.CompositeLit) bool {
	kind := optionsKind(pass.TypesInfo.TypeOf(lit))
	if kind == "" {
		return false
	}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			return true // a positional literal: assume it might
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok || (key.Name != "TaskQueue" && (key.Name != "Namespace" || kind != "ChildWorkflowOptions")) {
			continue
		}
		if val := pass.TypesInfo.Types[kv.Value].Value; val == nil || constant.StringVal(val) != "" {
			return true
		}
	}
	return false
}

// fixKey identifies a target for a suggested fix: the receiver's named type
// for a method, the package for a function.
func fixKey(fn *types.Func) (recvKey, pkgPath string) {
	sig := fn.Type().(*types.Signature)
	if sig.Recv() != nil {
		if named, ok := types.Unalias(temporalsdk.Deref(sig.Recv().Type())).(*types.Named); ok {
			obj := named.Obj()
			if obj.Pkg() != nil {
				return obj.Pkg().Path() + "." + obj.Name(), ""
			}
		}
		return "", ""
	}
	return "", fn.Pkg().Path()
}

// checkComplete reports, at each workflow registration on an owned worker,
// every activity or child workflow the workflow executes that the worker
// never registers. A worker whose registrations we can't all see is skipped
// for the kind we can't see.
func (p *pkgState) checkComplete(obj types.Object) {
	all := p.expand(obj)
	sort.SliceStable(all, func(i, j int) bool { return all[i].pos < all[j].pos })

	activities, workflows := map[string]bool{}, map[string]bool{}
	var openActivities, openWorkflows bool
	for _, r := range all {
		names := activities
		open := &openActivities
		if r.kind == kindWorkflow {
			names, open = workflows, &openWorkflows
		}
		if r.escapes {
			openActivities, openWorkflows = true, true
		} else if r.opaque {
			*open = true
		}
		for _, n := range append(append([]string(nil), r.names...), r.extra...) {
			names[n] = true
		}
	}

	var missing []missingExec
	for _, r := range all {
		if r.kind != kindWorkflow || r.opaque || r.noExecs() {
			continue
		}
		for _, e := range r.execList(p) {
			if e.Kind == execActivity && (openActivities || activities[e.Name]) {
				continue
			}
			if e.Kind == execChild && (openWorkflows || workflows[e.Name]) {
				continue
			}
			missing = append(missing, missingExec{r, e})
		}
	}
	p.reportMissing(obj, missing, all)
}

// missingExec is one execution a registered workflow makes that its worker
// never registers.
type missingExec struct {
	r *reg
	e execInfo
}

// noExecs reports whether a workflow registration names nothing whose
// executions we can read.
func (r *reg) noExecs() bool { return r.fn == nil && r.execs == nil }

// execList returns what the registered workflow executes.
func (r *reg) execList(p *pkgState) []execInfo {
	if r.fn != nil {
		return p.execsOf(r.fn)
	}
	return r.execs
}

// reportMissing reports, once per workflow registration, every execution its
// worker is missing: golangci-lint keeps one issue per line, so a second
// diagnostic at the same registration would be dropped. Every fixable missing
// name on the worker goes into one suggested fix, attached to the first
// diagnostic it covers, so a name executed by two workflows is registered
// once and two insertions never land on the same spot from different
// diagnostics.
func (p *pkgState) reportMissing(obj types.Object, missing []missingExec, all []*reg) {
	// Every registration is reported and golangci-lint drops the ones a
	// //nolint covers. The fix is the one place the directive matters here:
	// it must not register what a silenced workflow executes, and it must ride
	// on a diagnostic that survives, or the remaining ones lose it.
	var fixable []missingExec
	for _, m := range missing {
		if !p.suppressed(m.r.node) {
			fixable = append(fixable, m)
		}
	}
	fix, covers := p.combinedFix(obj, fixable, all)
	attached := false
	var order []*reg
	byReg := map[*reg][]execInfo{}
	for _, m := range missing {
		if byReg[m.r] == nil {
			order = append(order, m.r)
		}
		byReg[m.r] = append(byReg[m.r], m.e)
	}
	for _, r := range order {
		execs := byReg[r]
		wf := r.display
		if len(r.names) == 1 {
			wf = quote(r.names[0])
		}
		d := analysis.Diagnostic{Pos: r.node.Pos(), Message: missingMessage(r.label, wf+r.origin(), quote(obj.Name()), execs)}
		for _, e := range execs {
			if !attached && !p.suppressed(r.node) && covers[execKey(e)] {
				d.SuggestedFixes = []analysis.SuggestedFix{fix}
				attached = true
			}
		}
		p.pass.Report(d)
	}
}

// missingMessage words the diagnostic for one workflow registration.
func missingMessage(label, wf, worker string, execs []execInfo) string {
	describe := func(e execInfo) string {
		noun := "activity"
		if e.Kind == execChild {
			noun = "child workflow"
		}
		return fmt.Sprintf("%s %s (%s)", noun, quote(e.Name), e.Where)
	}
	if len(execs) == 1 {
		consequence := "every execution fails with ActivityNotRegisteredError"
		if execs[0].Kind == execChild {
			consequence = "the child's workflow task fails on every attempt"
		}
		return fmt.Sprintf("%s: workflow %s executes %s that is not registered on worker %s; %s (%s)",
			label, wf, describe(execs[0]), worker, consequence, tagComplete)
	}
	parts := make([]string, len(execs))
	for i, e := range execs {
		parts[i] = describe(e)
	}
	return fmt.Sprintf("%s: workflow %s executes %d targets not registered on worker %s: %s; each fails at run time (%s)",
		label, wf, len(execs), worker, strings.Join(parts, ", "), tagComplete)
}

func execKey(e execInfo) string { return fmt.Sprint(e.Kind, e.Name) }

// combinedFix builds one fix registering every missing name a sibling
// registration can reach, and the set of names it covers.
func (p *pkgState) combinedFix(obj types.Object, missing []missingExec, all []*reg) (analysis.SuggestedFix, map[string]bool) {
	covers := map[string]bool{}
	lines := map[ast.Stmt][]string{}
	var anchors []ast.Stmt
	for _, m := range missing {
		key := execKey(m.e)
		if covers[key] {
			continue
		}
		anchor, line, ok := p.fixLine(obj, m.e, all)
		if !ok {
			continue
		}
		covers[key] = true
		if lines[anchor] == nil {
			anchors = append(anchors, anchor)
		}
		lines[anchor] = append(lines[anchor], line)
	}
	fix := analysis.SuggestedFix{Message: fmt.Sprintf("register the missing targets on worker %s", quote(obj.Name()))}
	for _, anchor := range anchors {
		indent := p.indent(anchor.Pos())
		var text bytes.Buffer
		for _, line := range lines[anchor] {
			text.WriteString("\n" + indent + line)
		}
		at := p.lineEnd(anchor.End())
		fix.TextEdits = append(fix.TextEdits, analysis.TextEdit{Pos: at, End: at, NewText: text.Bytes()})
	}
	return fix, covers
}

// fixLine finds a registration on the same worker that already reaches a
// sibling of the missing target -- a method on a value of the same receiver
// type, or a function through the same package qualifier -- and returns the
// statement to insert after and the line to insert. A child workflow is
// registered the same way with RegisterWorkflow.
func (p *pkgState) fixLine(obj types.Object, e execInfo, all []*reg) (ast.Stmt, string, bool) {
	want, method := kindActivity, "RegisterActivity"
	if e.Kind == execChild {
		want, method = kindWorkflow, "RegisterWorkflow"
	}
	for _, r := range all {
		if r.kind != want || r.fixBase == "" || r.stmt == nil {
			continue
		}
		sameRecv := e.RecvKey != "" && r.recvKey == e.RecvKey
		samePkg := e.PkgPath != "" && r.pkgPath == e.PkgPath
		if !sameRecv && !samePkg {
			continue
		}
		if !token.IsExported(e.Name) && r.targetPkg != p.pass.Pkg.Path() {
			continue
		}
		return r.stmt, fmt.Sprintf("%s.%s(%s.%s)", obj.Name(), method, r.fixBase, e.Name), true
	}
	return nil, "", false
}

// lineEnd returns the end of the line pos is on, past any trailing comment, so
// an inserted line never splits a statement from its comment.
func (p *pkgState) lineEnd(pos token.Pos) token.Pos {
	f := p.pass.Fset.File(pos)
	line := f.Line(pos)
	if line == f.LineCount() {
		return token.Pos(f.Base() + f.Size())
	}
	return f.LineStart(line+1) - 1
}

// indent returns the indentation of a statement starting at pos: gofmt
// indents with one tab per level, so the column says how many.
func (p *pkgState) indent(pos token.Pos) string {
	return strings.Repeat("\t", p.pass.Fset.Position(pos).Column-1)
}
