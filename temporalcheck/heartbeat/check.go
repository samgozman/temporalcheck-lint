package heartbeat

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/ctxflow"
	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/nolint"
)

// check reports an ExecuteActivity call whose options set a HeartbeatTimeout
// for an activity that never heartbeats. Anything not fully in view (the
// options, the activity, a call the activity makes) leaves it silent.
func (p *pkgState) check(nl nolint.Info, fd *ast.FuncDecl, ex ctxflow.Exec) {
	// A known context is a plain variable or a With*Options call, never one
	// multi-value call spread over the arguments, so the activity is Args[1].
	if ex.Kind != ctxflow.Activity || !ex.Known {
		return
	}
	lit, factory := p.optionsLit(ex.Ctx.Opts[ctxflow.Activity])
	if lit == nil {
		return
	}
	at, hb := p.heartbeatTimeout(lit)
	if at == nil || p.closesFirst(lit, hb) {
		return
	}
	// The function that builds the literal, the factory or the workflow itself,
	// may be handed a zero timeout by its caller: opts(0), or an input field.
	if factory != nil {
		fd = factory
	}
	if p.readsParams(fd, at) {
		return
	}
	fn := staticCallee(p.pass, ast.Unparen(ex.Call.Args[1]))
	if fn == nil || p.targetVerdict(fn) != never {
		return
	}
	if nl.SuppressesAt(p.pass.Fset, ex.Call.Lparen) {
		return
	}
	p.pass.Reportf(ex.Call.Lparen,
		"activity %q never calls activity.RecordHeartbeat, so the HeartbeatTimeout set at %s can't work as intended; heartbeat from the activity or drop the timeout (%s)",
		fn.Name(), shortPos(p.pass.Fset.Position(at.Pos())), tagHeartbeat)
}

// optionsLit resolves an options expression to the ActivityOptions literal it
// stands for: the literal itself, a variable initialized with one and never
// changed, or a call to a function here whose body starts by returning one,
// which is then returned as the factory. An exported package variable may be
// changed from another package, so it is skipped.
func (p *pkgState) optionsLit(expr ast.Expr) (*ast.CompositeLit, *ast.FuncDecl) {
	var factory *ast.FuncDecl
	switch e := ast.Unparen(expr).(type) {
	case *ast.Ident:
		v, _ := p.pass.TypesInfo.Uses[e].(*types.Var)
		b := p.bindings[v]
		if b == nil || b.mutated || (v.Exported() && v.Parent() == v.Pkg().Scope()) {
			return nil, nil
		}
		expr = b.value
	case *ast.CallExpr:
		fn := staticCallee(p.pass, ast.Unparen(e.Fun))
		factory = p.decls[fn]
		if factory == nil {
			return nil, nil
		}
		// A function with a result ends in a terminating statement, so its
		// body is never empty.
		ret, ok := factory.Body.List[0].(*ast.ReturnStmt)
		if !ok || len(ret.Results) != 1 {
			return nil, nil
		}
		expr = ret.Results[0]
	}
	// WithActivityOptions takes an ActivityOptions, so a literal that reaches it
	// is one.
	lit, _ := ast.Unparen(expr).(*ast.CompositeLit)
	return lit, factory
}

// readsParams reports whether n refers to a parameter or the receiver of fd.
func (p *pkgState) readsParams(fd *ast.FuncDecl, n ast.Node) bool {
	var recv []*ast.Field
	if fd.Recv != nil {
		recv = fd.Recv.List
	}
	params := map[types.Object]bool{}
	for _, field := range slices.Concat(recv, fd.Type.Params.List) {
		for _, name := range field.Names {
			params[p.pass.TypesInfo.Defs[name]] = true
		}
	}
	delete(params, nil) // a blank name defines nothing
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && params[p.pass.TypesInfo.Uses[id]] {
			found = true
		}
		return !found
	})
	return found
}

// heartbeatTimeout returns the HeartbeatTimeout element of an ActivityOptions
// literal and its value when it sets a non-zero value (any non-constant value
// counts), or nils.
func (p *pkgState) heartbeatTimeout(lit *ast.CompositeLit) (ast.Expr, ast.Expr) {
	elt, val := p.field(lit, "HeartbeatTimeout")
	if elt == nil {
		return nil, nil
	}
	if c := p.pass.TypesInfo.Types[val].Value; c != nil && constant.Sign(c) == 0 {
		return nil, nil
	}
	return elt, val
}

// closesFirst reports a constant HeartbeatTimeout no shorter than a constant
// StartToCloseTimeout or ScheduleToCloseTimeout: the attempt is closed before
// a missing heartbeat could ever time it out, so the timeout does no harm.
func (p *pkgState) closesFirst(lit *ast.CompositeLit, hb ast.Expr) bool {
	hbc := p.pass.TypesInfo.Types[hb].Value
	if hbc == nil {
		return false
	}
	for _, name := range []string{"StartToCloseTimeout", "ScheduleToCloseTimeout"} {
		if _, val := p.field(lit, name); val != nil {
			c := p.pass.TypesInfo.Types[val].Value
			if c != nil && constant.Sign(c) > 0 && constant.Compare(hbc, token.GEQ, c) {
				return true
			}
		}
	}
	return false
}

// field returns the element of an ActivityOptions literal that sets the named
// field, and the value it sets, or nils. A positional literal is read by the
// field's index.
func (p *pkgState) field(lit *ast.CompositeLit, name string) (ast.Expr, ast.Expr) {
	st := types.Unalias(p.pass.TypesInfo.TypeOf(lit)).Underlying().(*types.Struct)
	for i, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if kv.Key.(*ast.Ident).Name == name {
				return elt, kv.Value
			}
		} else if st.Field(i).Name() == name {
			return elt, elt
		}
	}
	return nil, nil
}

// shortPos renders a position as "dir/file.go:line": short enough for a
// message, unambiguous enough to find.
func shortPos(pos token.Position) string {
	dir := filepath.Base(filepath.Dir(pos.Filename))
	return dir + "/" + filepath.Base(pos.Filename) + ":" + strconv.Itoa(pos.Line)
}
