package heartbeat

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/temporalsdk"
	"golang.org/x/tools/go/analysis"
)

// verdict is what we know about whether a function heartbeats. Higher wins
// when combining a function with what it calls: one path that heartbeats is
// enough, and one we can't follow makes "never" uncertain.
type verdict uint8

const (
	never   verdict = iota // no path reaches RecordHeartbeat
	unknown                // a call we can't follow may
	beats                  // some path calls RecordHeartbeat
)

// heartbeatFact marks an exported function that heartbeats, or may through a
// call we can't follow. Absence means it never does.
type heartbeatFact struct {
	Unknown bool
}

func (*heartbeatFact) AFact() {}

func (f *heartbeatFact) String() string {
	if f.Unknown {
		return "may heartbeat"
	}
	return "heartbeats"
}

// reachFact marks a package that imports the SDK, directly or through another
// package. Code that can't see the SDK can only heartbeat through code handed
// to it, so its calls through an interface or func value are not held against
// its callers.
type reachFact struct{}

func (*reachFact) AFact() {}

func (*reachFact) String() string { return "reaches the Temporal SDK" }

// inSDK reports whether path is one of the SDK's own packages. They are
// analyzed like any dependency, but their internals dispatch through
// interfaces everywhere; only RecordHeartbeat itself heartbeats.
func inSDK(path string) bool {
	return path == temporalsdk.SDKModule || strings.HasPrefix(path, temporalsdk.SDKModule+"/")
}

// pkgState holds what the analyzer knows about one package.
type pkgState struct {
	pass *analysis.Pass
	// reach is set when the package imports the SDK, directly or not.
	reach bool
	// funcs lists the functions declared here, in source order; verdicts holds
	// each one's verdict, solved over the calls between them.
	funcs    []*types.Func
	verdicts map[*types.Func]verdict
	// bindings records how each variable in the package is defined and
	// whether it is ever changed, to resolve an options variable to its literal.
	bindings map[*types.Var]*binding
	// decls maps each function declared here to its declaration.
	decls map[*types.Func]*ast.FuncDecl
	// ctx is context.Context, or nil when no package in view declares it.
	ctx *types.Interface
}

func newPkgState(pass *analysis.Pass) *pkgState {
	p := &pkgState{
		pass:     pass,
		verdicts: map[*types.Func]verdict{},
		decls:    map[*types.Func]*ast.FuncDecl{},
		ctx:      contextIface(pass.Pkg),
	}
	for _, imp := range pass.Pkg.Imports() {
		if inSDK(imp.Path()) || pass.ImportPackageFact(imp, new(reachFact)) {
			p.reach = true
			break
		}
	}
	if p.reach {
		pass.ExportPackageFact(&reachFact{})
	}
	p.solve()
	p.bindings = collectBindings(pass)
	return p
}

// solve computes every function's verdict: first from its own body, then,
// until nothing changes, raised by the verdicts of the same-package functions
// it refers to. Verdicts only rise, so recursion settles.
func (p *pkgState) solve() {
	edges := map[*types.Func][]*types.Func{}
	for _, file := range p.pass.Files {
		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			fn := p.pass.TypesInfo.Defs[fd.Name].(*types.Func)
			p.funcs = append(p.funcs, fn)
			p.decls[fn] = fd
			p.verdicts[fn], edges[fn] = p.scan(fd.Body)
		}
	}
	for changed := true; changed; {
		changed = false
		for _, fn := range p.funcs {
			v := p.verdicts[fn]
			for _, callee := range edges[fn] {
				v = max(v, p.verdicts[callee])
			}
			if v != p.verdicts[fn] {
				p.verdicts[fn] = v
				changed = true
			}
		}
	}
}

// scan judges a body on its own, closures included (a heartbeat often runs in
// a goroutine), and returns the same-package functions it refers to. A
// function referred to without being called counts too: it is handed to
// something that may call it. So do the methods of a value built in the body
// or handed to an interface or constrained type parameter. A context that
// leaves the body other than as a call argument, or an activity that completes
// asynchronously, may be heartbeated where we can't see.
func (p *pkgState) scan(body *ast.BlockStmt) (verdict, []*types.Func) {
	v := never
	var edges []*types.Func
	ref := func(fn *types.Func) {
		if abstract(fn) {
			return // no body to follow; a call through it is a dynamic call
		}
		fn = fn.Origin()
		if fn.Pkg() == p.pass.Pkg {
			edges = append(edges, fn)
			return
		}
		v = max(v, p.calleeVerdict(fn))
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			switch obj := p.pass.TypesInfo.Uses[n].(type) {
			case *types.Func:
				ref(obj)
			case *types.Var:
				v = max(v, asyncVerdict(obj))
			}
		case *ast.CallExpr:
			if p.dynamicCtxCall(n) || p.handsOpaque(n) {
				v = max(v, unknown)
			}
			for _, m := range p.handedMethods(n) {
				ref(m)
			}
		case *ast.CompositeLit:
			// A value built here may be handed on as an interface, through a
			// variable or a field, and have its methods called.
			for _, m := range methods(types.NewPointer(p.pass.TypesInfo.TypeOf(n))) {
				ref(m)
			}
		}
		if p.ctxEscapes(n) {
			v = max(v, unknown)
		}
		return true
	})
	return v, edges
}

// abstract reports whether fn is an interface method, which has no body to
// follow; a call through it is judged by dynamicCtxCall.
func abstract(fn *types.Func) bool {
	recv := fn.Type().(*types.Signature).Recv()
	return recv != nil && types.IsInterface(recv.Type())
}

// calleeVerdict is the verdict of a function declared in another package, as
// something this package calls. A package that can't see the SDK may only
// "maybe" heartbeat through an interface or func value: a library dispatching
// to code injected elsewhere, which we don't hold against the caller.
func (p *pkgState) calleeVerdict(fn *types.Func) verdict {
	v := p.targetVerdict(fn)
	if v == unknown && !p.pass.ImportPackageFact(fn.Pkg(), new(reachFact)) {
		return never
	}
	return v
}

// targetVerdict is the verdict of a function as an activity: in this package
// solved directly, elsewhere read from its fact.
func (p *pkgState) targetVerdict(fn *types.Func) verdict {
	if fn.Pkg() == p.pass.Pkg {
		return p.verdicts[fn]
	}
	if inSDK(fn.Pkg().Path()) {
		if fn.Pkg().Path() == temporalsdk.ActivityPkg && fn.Name() == "RecordHeartbeat" {
			return beats
		}
		return never
	}
	var fact heartbeatFact
	if !p.pass.ImportObjectFact(fn, &fact) {
		return never
	}
	if fact.Unknown {
		return unknown
	}
	return beats
}

// dynamicCtxCall reports a call through an interface or a func value that
// receives a context.Context: it may reach code that heartbeats, wherever that
// code is injected from.
func (p *pkgState) dynamicCtxCall(call *ast.CallExpr) bool {
	fun := ast.Unparen(call.Fun)
	if _, ok := fun.(*ast.FuncLit); ok {
		return false // its body is scanned in place
	}
	if tv := p.pass.TypesInfo.Types[fun]; tv.IsType() || tv.IsBuiltin() {
		return false
	}
	if staticCallee(p.pass, fun) != nil {
		return false
	}
	for _, arg := range call.Args {
		if p.isCtx(p.pass.TypesInfo.TypeOf(arg)) {
			return true
		}
	}
	return false
}

// staticCallee resolves a function expression to the (generic, if
// instantiated) function or concrete method it names, or nil for an interface
// method or a func value.
func staticCallee(pass *analysis.Pass, fun ast.Expr) *types.Func {
	switch ix := fun.(type) {
	case *ast.IndexExpr: // f[T](...) calls the generic f
		fun = ix.X
	case *ast.IndexListExpr:
		fun = ix.X
	}
	var id *ast.Ident
	switch fun := fun.(type) {
	case *ast.Ident:
		id = fun
	case *ast.SelectorExpr:
		id = fun.Sel
	default:
		return nil
	}
	fn, _ := pass.TypesInfo.Uses[id].(*types.Func)
	if fn == nil || abstract(fn) {
		return nil
	}
	return fn.Origin()
}

// handedMethods returns the methods of each concrete value a call passes where
// a non-empty interface, or a type parameter constrained by one, is expected:
// the callee may call them, as io.Copy calls Read on a reader that heartbeats
// as it goes.
func (p *pkgState) handedMethods(call *ast.CallExpr) []*types.Func {
	fun := ast.Unparen(call.Fun)
	tv := p.pass.TypesInfo.Types[fun]
	if tv.IsType() || tv.IsBuiltin() {
		return nil
	}
	sig, ok := tv.Type.Underlying().(*types.Signature)
	if !ok {
		return nil // a call through a type parameter
	}
	// An instance's parameters show the argument's own type; the generic
	// declaration shows the constraint, which says what the callee may call.
	if fn := staticCallee(p.pass, fun); fn != nil && fn.Type().(*types.Signature).TypeParams().Len() > 0 {
		sig = fn.Type().(*types.Signature)
	}
	var out []*types.Func
	for i, arg := range call.Args {
		iface, ok := paramType(sig, i).Underlying().(*types.Interface)
		if !ok || iface.NumMethods() == 0 {
			continue
		}
		// An interface value's methods are abstract; ref drops them.
		out = append(out, methods(p.pass.TypesInfo.TypeOf(arg))...)
	}
	return out
}

// handsOpaque reports a call that hands a value we can't follow (see opaque)
// to a function that may heartbeat through such a value. The callee's own
// "may" is not held against its callers when its package can't see the SDK,
// but here the caller supplies what it dispatches to: an injected progress
// reporter, say. The standard library only calls back into what it is handed
// directly; the interfaces inside its own types (an *http.Request's Body, an
// *slog.Logger's Handler) are its plumbing, or were handed to it earlier,
// where handedMethods and this check saw them.
func (p *pkgState) handsOpaque(call *ast.CallExpr) bool {
	fn := staticCallee(p.pass, ast.Unparen(call.Fun))
	if fn == nil || p.targetVerdict(fn) != unknown {
		return false
	}
	std := isStd(fn.Pkg().Path())
	for _, arg := range call.Args {
		if std && !p.directlyOpaque(arg) {
			continue
		}
		if p.opaque(arg) {
			return true
		}
	}
	return false
}

// directlyOpaque reports an argument that is itself a func value or a
// non-empty interface other than a context or an error, not merely a value
// holding one.
func (p *pkgState) directlyOpaque(arg ast.Expr) bool {
	t := p.pass.TypesInfo.TypeOf(arg)
	switch t.Underlying().(type) {
	case *types.Signature:
		return true
	case *types.Interface:
		// An any argument (a log attribute, a format operand) is only
		// formatted, not called back.
		iface := t.Underlying().(*types.Interface)
		return iface.NumMethods() > 0 && !p.isCtx(t) && !types.Identical(t, errorType)
	}
	return false
}

// stdRoots are the first path elements of the standard library's packages. A
// root added by a later Go release is treated as any library, which only
// keeps the check quieter.
var stdRoots = map[string]bool{
	"archive": true, "bufio": true, "bytes": true, "cmp": true, "compress": true,
	"container": true, "context": true, "crypto": true, "database": true,
	"debug": true, "embed": true, "encoding": true, "errors": true, "expvar": true,
	"flag": true, "fmt": true, "go": true, "hash": true, "html": true, "image": true,
	"index": true, "internal": true, "io": true, "iter": true, "log": true,
	"maps": true, "math": true, "mime": true, "net": true, "os": true, "path": true,
	"plugin": true, "reflect": true, "regexp": true, "runtime": true,
	"slices": true, "sort": true, "strconv": true, "strings": true,
	"structs": true, "sync": true, "syscall": true, "testing": true, "text": true,
	"time": true, "unicode": true, "unique": true, "unsafe": true, "vendor": true,
	"weak": true,
}

// isStd reports whether path is a standard-library package.
func isStd(path string) bool {
	root, _, _ := strings.Cut(path, "/")
	return stdRoots[root]
}

// opaque reports an argument whose behaviour we can't follow: a func value
// that names no function and is no literal, or a value that holds, anywhere
// inside it, an interface or a func (a []Step, a struct with a callback).
func (p *pkgState) opaque(arg ast.Expr) bool {
	t := p.pass.TypesInfo.TypeOf(arg)
	if _, ok := t.Underlying().(*types.Signature); ok {
		_, lit := ast.Unparen(arg).(*ast.FuncLit)
		return !lit && staticCallee(p.pass, ast.Unparen(arg)) == nil
	}
	return p.dynamic(t, map[*types.Named]bool{})
}

// dynamic reports whether a value of type t is, or holds inside it, an
// interface other than a context or an error (whose methods don't heartbeat),
// or a func. seen stops at a named type already being looked through.
func (p *pkgState) dynamic(t types.Type, seen map[*types.Named]bool) bool {
	if p.isCtx(t) || types.Identical(t, errorType) {
		return false
	}
	if n, ok := types.Unalias(t).(*types.Named); ok {
		if seen[n] {
			return false
		}
		seen[n] = true
	}
	switch u := t.Underlying().(type) {
	case *types.Interface, *types.Signature:
		return true
	case *types.Pointer:
		return p.dynamic(u.Elem(), seen)
	case *types.Slice:
		return p.dynamic(u.Elem(), seen)
	case *types.Array:
		return p.dynamic(u.Elem(), seen)
	case *types.Chan:
		return p.dynamic(u.Elem(), seen)
	case *types.Map:
		return p.dynamic(u.Key(), seen) || p.dynamic(u.Elem(), seen)
	case *types.Struct:
		for i := range u.NumFields() {
			if p.dynamic(u.Field(i).Type(), seen) {
				return true
			}
		}
	}
	return false
}

var errorType = types.Universe.Lookup("error").Type()

// ctxEscapes reports a context handed on other than as a call argument: sent
// on a channel, stored in a field, an element, a dereferenced pointer or a
// package variable, or put in a composite literal. Whatever picks it up there
// may heartbeat with it.
func (p *pkgState) ctxEscapes(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.SendStmt:
		return p.isCtx(p.pass.TypesInfo.TypeOf(n.Value))
	case *ast.CompositeLit:
		for _, elt := range n.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				elt = kv.Value
			}
			if p.isCtx(p.pass.TypesInfo.TypeOf(elt)) {
				return true
			}
		}
	case *ast.AssignStmt:
		for i, lhs := range n.Lhs {
			ctx := p.isCtx(p.pass.TypesInfo.TypeOf(lhs)) ||
				(len(n.Lhs) == len(n.Rhs) && p.isCtx(p.pass.TypesInfo.TypeOf(n.Rhs[i])))
			if ctx && !p.localVar(lhs) {
				return true
			}
		}
	}
	return false
}

// localVar reports an assignment target that is a variable local to a
// function, or the blank identifier.
func (p *pkgState) localVar(lhs ast.Expr) bool {
	id, ok := ast.Unparen(lhs).(*ast.Ident)
	if !ok {
		return false
	}
	v, ok := p.pass.TypesInfo.ObjectOf(id).(*types.Var)
	return id.Name == "_" || ok && v.Parent() != v.Pkg().Scope()
}

// isCtx reports whether t is a context: context.Context, an interface that
// embeds it, or a type wrapping one. Each hands the activity's context on.
func (p *pkgState) isCtx(t types.Type) bool {
	return t != nil && p.ctx != nil && types.Implements(t, p.ctx)
}

// contextIface finds context.Context in pkg or the packages it imports,
// directly or not, nearest first: almost always a direct import. Package
// context itself is analyzed too, for the facts its functions export.
func contextIface(pkg *types.Package) *types.Interface {
	seen := map[*types.Package]bool{pkg: true}
	for queue := []*types.Package{pkg}; len(queue) > 0; queue = queue[1:] {
		if queue[0].Path() == temporalsdk.ContextPkg {
			return queue[0].Scope().Lookup("Context").Type().Underlying().(*types.Interface)
		}
		for _, imp := range queue[0].Imports() {
			if !seen[imp] {
				seen[imp] = true
				queue = append(queue, imp)
			}
		}
	}
	return nil
}

// asyncVerdict is unknown for activity.ErrResultPending and an activity info's
// TaskToken: an activity that completes asynchronously is heartbeated through
// the client, by whatever holds the token.
func asyncVerdict(v *types.Var) verdict {
	pkg := v.Pkg()
	if pkg != nil && inSDK(pkg.Path()) &&
		(v.IsField() && v.Name() == "TaskToken" || pkg.Path() == temporalsdk.ActivityPkg && v.Name() == "ErrResultPending") {
		return unknown
	}
	return never
}

// methods lists the method set of t.
func methods(t types.Type) []*types.Func {
	ms := types.NewMethodSet(t)
	out := make([]*types.Func, ms.Len())
	for i := range out {
		out[i] = ms.At(i).Obj().(*types.Func)
	}
	return out
}

// paramType is the type the i-th argument of a call is passed as. A slice
// spread into the variadic parameter (f(xs...)) is matched against the element
// type; a slice hands over no methods of its own worth following.
func paramType(sig *types.Signature, i int) types.Type {
	params := sig.Params()
	if !sig.Variadic() || i < params.Len()-1 {
		return params.At(i).Type()
	}
	return params.At(params.Len() - 1).Type().(*types.Slice).Elem()
}

// exportFacts exports a fact for every exported function that heartbeats or
// may. Only an exported function can be named from another package; callers
// here read the verdict directly.
func (p *pkgState) exportFacts() {
	for _, fn := range p.funcs {
		if !fn.Exported() {
			continue
		}
		switch p.verdicts[fn] {
		case beats:
			p.pass.ExportObjectFact(fn, &heartbeatFact{})
		case unknown:
			p.pass.ExportObjectFact(fn, &heartbeatFact{Unknown: true})
		}
	}
}

// binding is how a variable is defined: the value it is initialized with,
// and whether anything assigns to it, to one of its fields, or takes its
// address afterwards.
type binding struct {
	value   ast.Expr
	mutated bool
}

// collectBindings records the definition and any later change of every
// variable declared in the package.
func collectBindings(pass *analysis.Pass) map[*types.Var]*binding {
	out := map[*types.Var]*binding{}
	get := func(v *types.Var) *binding {
		if out[v] == nil {
			out[v] = &binding{}
		}
		return out[v]
	}
	def := func(id *ast.Ident, value ast.Expr) {
		if v, ok := pass.TypesInfo.Defs[id].(*types.Var); ok {
			get(v).value = value
		}
	}
	mutate := func(expr ast.Expr) {
		if v := rootVar(pass, expr); v != nil {
			get(v).mutated = true
		}
	}
	for _, file := range pass.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.ValueSpec:
				for i, id := range n.Names {
					def(id, valueAt(n.Values, i, len(n.Names)))
				}
			case *ast.AssignStmt:
				for i, lhs := range n.Lhs {
					if id, ok := lhs.(*ast.Ident); ok && n.Tok == token.DEFINE && pass.TypesInfo.Defs[id] != nil {
						def(id, valueAt(n.Rhs, i, len(n.Lhs)))
						continue
					}
					mutate(lhs)
				}
			case *ast.IncDecStmt:
				mutate(n.X)
			case *ast.RangeStmt:
				if n.Tok == token.ASSIGN {
					mutate(n.Key)
					mutate(n.Value)
				}
			case *ast.UnaryExpr:
				if n.Op == token.AND {
					mutate(n.X)
				}
			}
			return true
		})
	}
	return out
}

// valueAt is the value given to the i-th of n names, or nil when one
// multi-value call (or nothing) initializes them all.
func valueAt(values []ast.Expr, i, n int) ast.Expr {
	if len(values) != n {
		return nil
	}
	return values[i]
}

// rootVar is the variable an assignment target or an address-of operand
// changes: opts, opts.Field, opts.Field[i], pkg.Var. It is nil for anything
// rooted elsewhere (a call result, a dereferenced pointer we can't follow).
func rootVar(pass *analysis.Pass, expr ast.Expr) *types.Var {
	for {
		switch e := expr.(type) {
		case *ast.Ident:
			v, _ := pass.TypesInfo.ObjectOf(e).(*types.Var)
			return v
		case *ast.ParenExpr:
			expr = e.X
		case *ast.SelectorExpr:
			if v, ok := pass.TypesInfo.Uses[e.Sel].(*types.Var); ok && !v.IsField() {
				return v // a qualified package-level variable
			}
			expr = e.X
		case *ast.IndexExpr:
			expr = e.X
		case *ast.StarExpr:
			expr = e.X
		default:
			return nil
		}
	}
}
