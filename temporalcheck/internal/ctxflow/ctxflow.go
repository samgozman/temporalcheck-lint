// Package ctxflow tracks, within one function, which workflow.With*Options
// helpers have been applied to each workflow.Context variable, and with which
// options expression (through the SDK's single-field helpers, such as
// WithWorkflowID, too), then hands every workflow.Execute* call to a visitor
// together with what is known about the context it receives.
//
// The analysis is intra-procedural and conservative: a context variable becomes
// "unknown" on a bare parameter, an opaque reassignment, closure capture, or a
// value that depends on which branch, loop iteration or goto ran. Visitors must
// stay silent on unknown.
package ctxflow

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/temporalsdk"
	"golang.org/x/tools/go/analysis"
)

// Kind identifies one of the three execution flavors, each with its own options
// type, its own With*Options helper, and its own Execute* function.
type Kind uint8

// The execution flavors.
const (
	Activity Kind = iota
	LocalActivity
	Child
	numKinds
)

// KindSet is a set of kinds applied to a context, one bit per kind.
type KindSet uint8

// Bit returns the set holding only k.
func (k Kind) Bit() KindSet { return 1 << k }

// Has reports whether the set contains k.
func (s KindSet) Has(k Kind) bool { return s&k.Bit() != 0 }

// withFuncs maps each workflow.With*Options helper to the option kind it applies
// to the context it returns.
var withFuncs = map[string]Kind{
	"WithActivityOptions":      Activity,
	"WithLocalActivityOptions": LocalActivity,
	// WithChildOptions is the public name the SDK exports for the child-workflow
	// options setter (the underlying internal function is WithChildWorkflowOptions).
	"WithChildOptions": Child,
}

// fieldFuncs maps each workflow helper that sets one field of a kind's options
// to that kind. The SDK copies the options already on the context and changes
// that field, so the other kinds' options are kept and this kind's options
// expression no longer tells the whole story.
var fieldFuncs = map[string]Kind{
	"WithTaskQueue":              Activity,
	"WithScheduleToCloseTimeout": Activity,
	"WithScheduleToStartTimeout": Activity,
	"WithStartToCloseTimeout":    Activity,
	"WithHeartbeatTimeout":       Activity,
	"WithWaitForCancellation":    Activity,
	"WithRetryPolicy":            Activity,
	"WithPriority":               Activity,
	// These set the workflow options a child workflow starts with.
	"WithWorkflowNamespace":        Child,
	"WithWorkflowTaskQueue":        Child,
	"WithWorkflowID":               Child,
	"WithWorkflowRunTimeout":       Child,
	"WithWorkflowTaskTimeout":      Child,
	"WithDataConverter":            Child,
	"WithWorkflowPriority":         Child,
	"WithWorkflowVersioningIntent": Child,
}

// executeFuncs maps each workflow.Execute* function to the option kind it reads
// back out of the context it receives.
var executeFuncs = map[string]Kind{
	"ExecuteActivity":      Activity,
	"ExecuteLocalActivity": LocalActivity,
	"ExecuteChildWorkflow": Child,
}

// Ctx is what is known about a context value.
type Ctx struct {
	Set  KindSet // option kinds applied along the visible chain
	Last Kind    // the most recently applied kind
	// Opts holds, per kind, the options expression last applied: the second
	// argument of the With*Options call. Each helper replaces the whole options
	// struct of its kind, so the last one is the one in force.
	Opts [numKinds]ast.Expr
}

func (c Ctx) apply(k Kind, opts ast.Expr) Ctx {
	c.Set |= k.Bit()
	c.Last = k
	c.Opts[k] = opts
	return c
}

// Exec is one workflow.Execute* call met by the walk.
type Exec struct {
	Call *ast.CallExpr
	Func *types.Func
	Kind Kind // the option kind the call reads
	// Known is false when nothing is known about the context argument; Ctx is
	// then the zero value.
	Known bool
	Ctx   Ctx
	// Inline marks a context argument that is itself a With*Options call,
	// ExecuteActivity(workflow.WithActivityOptions(ctx, opts), ...).
	Inline bool
}

// Walk interprets body in source order and calls visit for every
// workflow.Execute* call outside nested function literals. A function literal's
// own calls are left out: its context may be configured at an unknown time.
func Walk(pass *analysis.Pass, body *ast.BlockStmt, visit func(Exec)) {
	w := &walker{
		pass:     pass,
		visit:    visit,
		poisoned: collectPoisoned(pass, body),
		body:     body,
		gotos:    collectGotos(pass, body),
	}
	w.walkStmts(body.List, &state{applied: map[*types.Var]Ctx{}})
}

// walker carries the per-function context for the walk. state (the mutable flow
// facts) is threaded separately so it can be cloned at control-flow boundaries.
type walker struct {
	pass  *analysis.Pass
	visit func(Exec)
	// poisoned vars are never tracked -- a context variable assigned inside a
	// closure could be reconfigured at an unknown time, so we cannot reason
	// about its value.
	poisoned map[*types.Var]bool
	body     *ast.BlockStmt
	// gotos maps each label a goto targets to the spans of source between the
	// label and each such goto.
	gotos map[*types.Label][]span
}

// span is a range of source positions.
type span struct{ from, to token.Pos }

// state holds the flow facts at a point in the walk: what is known about each
// tracked context variable's current value. Absence means "unknown".
type state struct {
	applied map[*types.Var]Ctx
}

func (s *state) clone() *state {
	out := &state{applied: make(map[*types.Var]Ctx, len(s.applied))}
	for k, v := range s.applied {
		out.applied[k] = v
	}
	return out
}

// walkStmts interprets a straight-line statement list in source order.
func (w *walker) walkStmts(stmts []ast.Stmt, st *state) {
	for _, stmt := range stmts {
		w.walkStmt(stmt, st)
	}
}

// walkStmt interprets one statement, updating st and visiting Execute* calls.
func (w *walker) walkStmt(stmt ast.Stmt, st *state) {
	switch s := stmt.(type) {
	case *ast.AssignStmt:
		w.handleAssign(s, st)
	case *ast.BlockStmt:
		// A bare nested block is sequential with its surroundings; no join to merge.
		w.walkStmts(s.List, st)
	case *ast.LabeledStmt:
		// Control reaches a goto's label also from the goto, after whatever ran
		// between them: a loop backwards, skipped assignments forwards.
		lbl, _ := w.pass.TypesInfo.Defs[s.Label].(*types.Label)
		for _, sp := range w.gotos[lbl] {
			w.resetSpan(sp, st)
		}
		w.walkStmt(s.Stmt, st)
	case *ast.IfStmt:
		w.walkIf(s, st)
	case *ast.ForStmt:
		w.walkFor(s, st)
	case *ast.RangeStmt:
		w.walkRange(s, st)
	case *ast.SwitchStmt:
		w.walkSwitch(s, st)
	case *ast.TypeSwitchStmt:
		w.walkTypeSwitch(s, st)
	case *ast.SelectStmt:
		w.walkSelect(s, st)
	default:
		// Any other statement (ExprStmt, ReturnStmt, GoStmt, DeferStmt, ...) cannot
		// branch and declares no tracked reassignment; just scan it for Execute*
		// calls.
		w.scanExecute(stmt, st)
	}
}

// handleAssign updates the flow facts for an assignment and visits any Execute*
// call on its right-hand side.
func (w *walker) handleAssign(s *ast.AssignStmt, st *state) {
	// An Execute* call can be the RHS of an assignment (future := ExecuteActivity(...));
	// it reads the pre-assignment context, so visit it before applying the update.
	for _, rhs := range s.Rhs {
		w.scanExecute(rhs, st)
	}

	// The only shape that derives a tracked context is a single
	// `lhs = workflow.With*Options(base, opts)`, or a field helper such as
	// `lhs = workflow.WithWorkflowID(base, id)` on a tracked base.
	if len(s.Lhs) == 1 && len(s.Rhs) == 1 {
		c, ok := w.derived(s.Rhs[0], st)
		if !ok {
			c, ok = w.field(s.Rhs[0], st)
		}
		if ok {
			if v := w.identVar(s.Lhs[0]); v != nil && !w.poisoned[v] {
				st.applied[v] = c
			}
			return
		}
		// A single assignment from anything else (an opaque helper returning a
		// Context, another variable, ...) makes the target's value unknown.
		if v := w.identVar(s.Lhs[0]); v != nil {
			delete(st.applied, v)
		}
		return
	}

	// A multi-value assignment to a context variable is equally opaque.
	for _, l := range s.Lhs {
		if v := w.identVar(l); v != nil {
			delete(st.applied, v)
		}
	}
}

// The control-flow walkers below all follow the same shape: interpret the branch
// bodies on a CLONE of the entry state (so a call inside a branch still sees what
// was configured before it), then, since we cannot know which branch ran, reset
// to "unknown" every context variable assigned anywhere in the construct. That
// makes "assigned in different branches with different options" collapse to
// unknown. A loop body (and a for loop's condition and post statement) starts
// from the entry state with whatever the loop assigns already reset, since an
// earlier iteration may have changed it.

func (w *walker) walkIf(s *ast.IfStmt, st *state) {
	entry := st.clone()
	if s.Init != nil {
		w.walkStmt(s.Init, entry)
	}
	w.scanExecute(s.Cond, entry)
	w.walkStmts(s.Body.List, entry.clone())
	if s.Else != nil {
		w.walkStmt(s.Else, entry.clone())
	}
	w.resetAssigned(s, st)
}

func (w *walker) walkFor(s *ast.ForStmt, st *state) {
	entry := st.clone()
	if s.Init != nil {
		w.walkStmt(s.Init, entry)
	}
	// A later iteration sees what the body and the post statement assigned.
	w.resetAssigned(s.Body, entry)
	if s.Post != nil {
		w.resetAssigned(s.Post, entry)
		w.walkStmt(s.Post, entry.clone())
	}
	w.scanExecute(s.Cond, entry)
	w.walkStmts(s.Body.List, entry.clone())
	w.resetAssigned(s, st)
}

func (w *walker) walkRange(s *ast.RangeStmt, st *state) {
	entry := st.clone()
	w.scanExecute(s.X, entry)
	// Each iteration assigns the key and value and sees what earlier ones did.
	body := entry.clone()
	w.resetAssigned(s, body)
	w.walkStmts(s.Body.List, body)
	w.resetAssigned(s, st)
}

func (w *walker) walkSwitch(s *ast.SwitchStmt, st *state) {
	entry := st.clone()
	if s.Init != nil {
		w.walkStmt(s.Init, entry)
	}
	w.scanExecute(s.Tag, entry)
	for _, cc := range s.Body.List {
		// A switch body's statements are always case clauses, so this holds.
		clause := cc.(*ast.CaseClause)
		for _, e := range clause.List {
			w.scanExecute(e, entry)
		}
		w.walkStmts(clause.Body, entry.clone())
	}
	w.resetAssigned(s, st)
}

func (w *walker) walkTypeSwitch(s *ast.TypeSwitchStmt, st *state) {
	entry := st.clone()
	if s.Init != nil {
		w.walkStmt(s.Init, entry)
	}
	if s.Assign != nil {
		w.walkStmt(s.Assign, entry)
	}
	for _, cc := range s.Body.List {
		// A type-switch body's statements are always case clauses, so this holds.
		clause := cc.(*ast.CaseClause)
		w.walkStmts(clause.Body, entry.clone())
	}
	w.resetAssigned(s, st)
}

func (w *walker) walkSelect(s *ast.SelectStmt, st *state) {
	entry := st.clone()
	for _, cc := range s.Body.List {
		// A select body's statements are always comm clauses, so this holds.
		clause := cc.(*ast.CommClause)
		branch := entry.clone()
		if clause.Comm != nil {
			w.walkStmt(clause.Comm, branch)
		}
		w.walkStmts(clause.Body, branch)
	}
	w.resetAssigned(s, st)
}

// scanExecute visits every workflow.Execute* call within node. It does not
// descend into nested function literals: a captured context is out of scope (its
// variable is poisoned), and a closure's own context is configured at an
// unknown time.
func (w *walker) scanExecute(node ast.Node, st *state) {
	if node == nil {
		return
	}
	ast.Inspect(node, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		fn := w.workflowFunc(call)
		if fn == nil {
			return true
		}
		k, ok := executeFuncs[fn.Name()]
		if !ok {
			return true
		}
		// A type-checked call to a real workflow.Execute* always has its leading
		// context argument.
		ex := Exec{Call: call, Func: fn, Kind: k}
		_, ex.Inline = w.with(call.Args[0])
		ex.Ctx, ex.Known = w.ctxOf(call.Args[0], st)
		w.visit(ex)
		return true
	})
}

// ctxOf returns what is known about a context expression: a tracked variable,
// or a With*Options call applied to one.
func (w *walker) ctxOf(expr ast.Expr, st *state) (Ctx, bool) {
	if c, ok := w.derived(expr, st); ok {
		return c, true
	}
	if c, ok := w.field(expr, st); ok {
		return c, true
	}
	v := w.identVar(expr)
	if v == nil {
		return Ctx{}, false
	}
	c, ok := st.applied[v]
	return c, ok
}

// derived reports whether expr is a workflow.With*Options call and, if so,
// the context it returns: its base's known options (none if the base isn't a
// tracked variable) with this helper's options applied on top.
func (w *walker) derived(expr ast.Expr, st *state) (Ctx, bool) {
	call, ok := w.with(expr)
	if !ok {
		return Ctx{}, false
	}
	k := withFuncs[w.workflowFunc(call).Name()]
	var base Ctx
	if v := w.identVar(call.Args[0]); v != nil {
		base = st.applied[v]
	}
	// Both arguments may come from one multi-value call, f(pair()); the options
	// expression is then not in view.
	var opts ast.Expr
	if len(call.Args) == 2 {
		opts = call.Args[1]
	}
	return base.apply(k, opts), true
}

// field reports whether expr is a field helper (fieldFuncs) applied to a
// tracked context variable and, if so, the context it returns. The helper's
// kind counts as applied, since the SDK creates its options when absent, but
// its options expression is dropped: the field may change what it said. On an
// untracked base it reports false, so a parameter context stays unknown.
func (w *walker) field(expr ast.Expr, st *state) (Ctx, bool) {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return Ctx{}, false
	}
	fn := w.workflowFunc(call)
	if fn == nil {
		return Ctx{}, false
	}
	k, ok := fieldFuncs[fn.Name()]
	if !ok {
		return Ctx{}, false
	}
	// A type-checked call to a real field helper always has its context.
	base, ok := w.ctxOf(call.Args[0], st)
	if !ok {
		return Ctx{}, false
	}
	return base.apply(k, nil), true
}

// with reports whether expr is a workflow.With*Options call.
func (w *walker) with(expr ast.Expr) (*ast.CallExpr, bool) {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return nil, false
	}
	fn := w.workflowFunc(call)
	if fn == nil {
		return nil, false
	}
	_, ok = withFuncs[fn.Name()]
	return call, ok
}

// workflowFunc resolves a call's callee to the workflow-package function it
// names, via Uses (not the source text) so aliased and dot imports still
// match. It returns nil for anything else.
func (w *walker) workflowFunc(call *ast.CallExpr) *types.Func {
	var id *ast.Ident
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		id = fun
	case *ast.SelectorExpr:
		id = fun.Sel
	default:
		return nil
	}
	fn, _ := w.pass.TypesInfo.Uses[id].(*types.Func)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != temporalsdk.WorkflowPkg {
		return nil
	}
	return fn
}

// identVar returns the variable an expression names, or nil if the expression is
// not a plain identifier bound to a variable (a struct field, a call result, the
// blank identifier). Only plain variables are trackable.
func (w *walker) identVar(expr ast.Expr) *types.Var {
	id, ok := expr.(*ast.Ident)
	if !ok {
		return nil
	}
	v, _ := w.pass.TypesInfo.ObjectOf(id).(*types.Var)
	return v
}

// collectPoisoned finds every variable assigned inside a function literal in the
// body. Such a variable may be a captured context reconfigured by the closure at
// an unknown time, so we refuse to track it at all -- the closure-capture bail.
func collectPoisoned(pass *analysis.Pass, body *ast.BlockStmt) map[*types.Var]bool {
	poisoned := map[*types.Var]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		lit, ok := n.(*ast.FuncLit)
		if !ok {
			return true
		}
		ast.Inspect(lit.Body, func(m ast.Node) bool {
			for _, target := range AssignTargets(m) {
				id, ok := target.(*ast.Ident)
				if !ok {
					continue
				}
				if v, _ := pass.TypesInfo.ObjectOf(id).(*types.Var); v != nil {
					poisoned[v] = true
				}
			}
			return true
		})
		return true
	})
	return poisoned
}

// collectGotos maps each label a goto in body targets to the spans between the
// label and its gotos.
func collectGotos(pass *analysis.Pass, body *ast.BlockStmt) map[*types.Label][]span {
	gotos := map[*types.Label][]span{}
	ast.Inspect(body, func(n ast.Node) bool {
		if b, ok := n.(*ast.BranchStmt); ok && b.Tok == token.GOTO {
			lbl := pass.TypesInfo.Uses[b.Label].(*types.Label)
			gotos[lbl] = append(gotos[lbl], span{min(lbl.Pos(), b.Pos()), max(lbl.Pos(), b.End())})
		}
		return true
	})
	return gotos
}

// resetSpan drops to "unknown" every tracked context variable assigned within a
// span of the function body.
func (w *walker) resetSpan(sp span, st *state) {
	ast.Inspect(w.body, func(n ast.Node) bool {
		if n != nil && n.Pos() >= sp.from && n.Pos() < sp.to {
			w.resetAssigned(n, st)
			return false
		}
		return true
	})
}

// resetAssigned drops to "unknown" every tracked context variable assigned
// anywhere within node: after a control-flow construct, since we cannot know
// which branch executed, and at the top of a loop body, since an earlier
// iteration may have run.
func (w *walker) resetAssigned(node ast.Node, st *state) {
	ast.Inspect(node, func(n ast.Node) bool {
		for _, target := range AssignTargets(n) {
			if v := w.identVar(target); v != nil {
				delete(st.applied, v)
			}
		}
		return true
	})
}

// AssignTargets returns the expressions a statement assigns to, across the
// assignment forms that can carry a variable.
func AssignTargets(n ast.Node) []ast.Expr {
	switch s := n.(type) {
	case *ast.AssignStmt:
		return s.Lhs
	case *ast.IncDecStmt:
		return []ast.Expr{s.X}
	case *ast.RangeStmt:
		var out []ast.Expr
		if s.Key != nil {
			out = append(out, s.Key)
		}
		if s.Value != nil {
			out = append(out, s.Value)
		}
		return out
	default:
		return nil
	}
}
