package registration

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"path/filepath"
	"strconv"

	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/nolint"
	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/temporalsdk"
	"golang.org/x/tools/go/analysis"
)

// kind separates the two registries: an activity and a workflow may share a
// name without conflict.
type kind int

const (
	kindActivity kind = iota
	kindWorkflow
)

func (k kind) noun() string {
	if k == kindActivity {
		return "activity"
	}
	return "workflow"
}

// method describes one worker Register* method.
type method struct {
	kind        kind
	withOptions bool
	dynamic     bool
}

// registerMethods are the Register* methods of worker.ActivityRegistry and
// worker.WorkflowRegistry, which worker.Registry and worker.Worker embed.
var registerMethods = map[string]method{
	"RegisterActivity":            {kind: kindActivity},
	"RegisterActivityWithOptions": {kind: kindActivity, withOptions: true},
	"RegisterDynamicActivity":     {kind: kindActivity, dynamic: true},
	"RegisterWorkflow":            {kind: kindWorkflow},
	"RegisterWorkflowWithOptions": {kind: kindWorkflow, withOptions: true},
	"RegisterDynamicWorkflow":     {kind: kindWorkflow, dynamic: true},
}

// registryTypes are the worker interfaces a helper parameter may carry; a
// value of any of them can have activities or workflows registered on it.
var registryTypes = []string{"Worker", "Registry", "ActivityRegistry", "WorkflowRegistry"}

// registerMethod reports whether fn is one of the worker Register* methods.
// TestWorkflowEnvironment's Register* methods don't match: the test env turns
// the duplicate check off.
func registerMethod(fn *types.Func) (method, bool) {
	if fn.Pkg() == nil || fn.Pkg().Path() != temporalsdk.WorkerPkg {
		return method{}, false
	}
	m, ok := registerMethods[fn.Name()]
	if !ok {
		return method{}, false
	}
	if !temporalsdk.IsReceiver(fn, temporalsdk.WorkerPkg, "ActivityRegistry") &&
		!temporalsdk.IsReceiver(fn, temporalsdk.WorkerPkg, "WorkflowRegistry") {
		return method{}, false
	}
	return m, true
}

// isRegistry reports whether t is one of the worker registry interfaces.
func isRegistry(t types.Type) bool {
	for _, name := range registryTypes {
		if temporalsdk.Named(t, temporalsdk.WorkerPkg, name) {
			return true
		}
	}
	return false
}

// reg is one registration on a worker value: a direct Register* call, or one
// a helper makes on the worker it was passed.
type reg struct {
	kind kind
	// names are the names the SDK registers. Duplicates are keyed on these.
	names []string
	// opaque marks a registration whose names we can't resolve.
	opaque bool
	// escapes marks a placeholder for a helper call we can't follow.
	escapes bool
	dynamic bool
	// noCheck marks DisableAlreadyRegisteredCheck: the call never panics itself.
	noCheck bool
	display string // the target as written, e.g. "a.Charge"
	where   string // "dir/file.go:line" of the Register* call
	// label prefixes a diagnostic reported at this registration: the Register*
	// method, or the helper whose call expanded into it.
	label string
	// helperWhere is set when the registration came out of a helper: where the
	// helper itself registers it.
	helperWhere string
	// extra are names that are not registered but still resolve to this target:
	// a function registered under a Name is also found by its own name.
	extra []string
	// fn is the function or method registered, when the target names one; for
	// a workflow it is what the completeness check reads the executions of.
	fn *types.Func
	// execs are what a workflow registered in a helper executes, from the fact.
	execs []execInfo
	// For a suggested fix: the expression a sibling target can be reached
	// through ("acts" in acts.Charge, "payments" in payments.Notify), the
	// receiver type or package that identifies it, the target's package, and
	// the statement to insert after.
	fixBase   string
	recvKey   string
	pkgPath   string
	targetPkg string
	stmt      ast.Stmt
	pos       token.Pos // where to report in this package
	node      ast.Node  // the call to report at and check //nolint against
	group     int       // registrations expanded from one helper call share a group
	blocks    []ast.Node
}

// origin names where a registration expanded from a helper actually happens.
func (r *reg) origin() string {
	if r.helperWhere == "" {
		return ""
	}
	return " (registered at " + r.helperWhere + ")"
}

// collect walks the package once, gathering registrations, helper calls and
// escapes for every worker value.
func collect(pass *analysis.Pass) *pkgState {
	p := &pkgState{
		pass:        pass,
		regs:        map[types.Object][]*reg{},
		helperCalls: map[types.Object][]*helperCall{},
		escapes:     map[types.Object]bool{},
		assigns:     map[types.Object]int{},
		reassigned:  map[types.Object]bool{},
		seen:        map[types.Object]bool{},
		nolint:      map[*token.File]nolint.Info{},
		paramMemo:   map[*types.Func]map[int]*paramRegs{},
		inProgress:  map[*types.Func]bool{},
		funcs:       map[*types.Func]*ast.FuncDecl{},
		owned:       map[types.Object]bool{},
	}
	for _, file := range pass.Files {
		p.nolint[pass.Fset.File(file.Pos())] = nolint.Collect(pass.Fset, file)
		for _, decl := range file.Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok {
				if fn, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func); ok {
					p.funcs[fn] = fd
				}
			}
		}
		p.walkFile(file)
	}
	for obj, n := range p.assigns {
		if n > 1 {
			p.reassigned[obj] = true
		}
	}
	return p
}

// walkFile visits every identifier that names a worker value and classifies
// the use, keeping a stack of the enclosing blocks.
func (p *pkgState) walkFile(file *ast.File) {
	var stack []ast.Node
	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		switch node := n.(type) {
		case *ast.FuncDecl:
			p.paramDefs(node.Type)
		case *ast.FuncLit:
			p.paramDefs(node.Type)
		case *ast.AssignStmt:
			p.assignments(node)
		case *ast.ValueSpec:
			p.valueSpec(node)
		case *ast.CallExpr:
			var parent ast.Node
			if len(stack) > 0 {
				parent = stack[len(stack)-1]
			}
			p.call(node, parent, blocksOf(stack))
		}
		stack = append(stack, n)
		return true
	})
	p.escapingUses(file)
}

func blocksOf(stack []ast.Node) []ast.Node {
	var out []ast.Node
	for _, n := range stack {
		switch n.(type) {
		case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause:
			out = append(out, n)
		}
	}
	return out
}

// workerObj returns the worker value an expression names, or nil if it is not
// a plain identifier of a registry type.
func (p *pkgState) workerObj(expr ast.Expr) types.Object {
	id, ok := ast.Unparen(expr).(*ast.Ident)
	if !ok {
		return nil
	}
	obj, ok := p.pass.TypesInfo.ObjectOf(id).(*types.Var)
	if !ok || !isRegistry(obj.Type()) {
		return nil
	}
	return obj
}

func (p *pkgState) paramDefs(ft *ast.FuncType) {
	for _, field := range ft.Params.List {
		for _, name := range field.Names {
			if obj := p.workerObj(name); obj != nil {
				p.assigns[obj]++
			}
		}
	}
}

func (p *pkgState) assignments(s *ast.AssignStmt) {
	for i, lhs := range s.Lhs {
		if obj := p.workerObj(lhs); obj != nil {
			p.assigns[obj]++
			if len(s.Lhs) == len(s.Rhs) && p.isWorkerNew(s.Rhs[i]) {
				p.owned[obj] = true
			}
		}
	}
}

// isWorkerNew reports whether expr is a call to worker.New.
func (p *pkgState) isWorkerNew(expr ast.Expr) bool {
	call, ok := ast.Unparen(expr).(*ast.CallExpr)
	if !ok {
		return false
	}
	fn := staticCallee(p.pass, call)
	return fn != nil && fn.Pkg().Path() == temporalsdk.WorkerPkg && fn.Name() == "New"
}

func (p *pkgState) valueSpec(s *ast.ValueSpec) {
	if len(s.Values) == 0 {
		return // a bare declaration assigns nothing yet
	}
	for i, name := range s.Names {
		if obj := p.workerObj(name); obj != nil {
			p.assigns[obj]++
			if len(s.Names) == len(s.Values) && p.isWorkerNew(s.Values[i]) {
				p.owned[obj] = true
			}
		}
	}
}

// call records a Register* call on a worker value, or a call that passes a
// worker value on to a helper.
func (p *pkgState) call(call *ast.CallExpr, parent ast.Node, blocks []ast.Node) {
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		if fn, ok := p.pass.TypesInfo.Uses[sel.Sel].(*types.Func); ok {
			if m, ok := registerMethod(fn); ok {
				if obj := p.workerObj(sel.X); obj != nil {
					p.note(obj)
					r := p.registration(call, fn.Name(), m, blocks)
					r.stmt, _ = parent.(*ast.ExprStmt)
					p.regs[obj] = append(p.regs[obj], r)
				}
				return
			}
		}
	}
	for i, arg := range call.Args {
		obj := p.workerObj(arg)
		if obj == nil {
			continue
		}
		callee := staticCallee(p.pass, call)
		if callee != nil && !registryParam(callee, i) {
			continue // the callee can't register on a parameter of another type
		}
		p.note(obj)
		p.helperCalls[obj] = append(p.helperCalls[obj], &helperCall{call: call, callee: callee, index: i, blocks: blocks})
	}
}

// registryParam reports whether the callee's i-th parameter is a worker
// registry type. A variadic tail is treated as unresolvable (false only when
// its element type is not a registry).
func registryParam(fn *types.Func, i int) bool {
	sig := fn.Type().(*types.Signature)
	params := sig.Params()
	if sig.Variadic() && i >= params.Len()-1 {
		elem := params.At(params.Len() - 1).Type().(*types.Slice).Elem()
		return isRegistry(elem)
	}
	return i < params.Len() && isRegistry(params.At(i).Type())
}

// staticCallee resolves a call to the function or concrete method it names,
// or nil for a call through an interface, a func value, or a conversion.
func staticCallee(pass *analysis.Pass, call *ast.CallExpr) *types.Func {
	fun := ast.Unparen(call.Fun)
	// An explicit instantiation, f[T](...), calls the generic f.
	switch ix := fun.(type) {
	case *ast.IndexExpr:
		fun = ix.X
	case *ast.IndexListExpr:
		fun = ix.X
	}
	switch fun := fun.(type) {
	case *ast.Ident:
		fn, _ := pass.TypesInfo.Uses[fun].(*types.Func)
		return origin(fn)
	case *ast.SelectorExpr:
		if sel := pass.TypesInfo.Selections[fun]; sel != nil {
			if types.IsInterface(sel.Recv()) && sel.Kind() == types.MethodVal {
				return nil
			}
			fn, _ := sel.Obj().(*types.Func)
			return origin(fn)
		}
		fn, _ := pass.TypesInfo.Uses[fun.Sel].(*types.Func)
		return origin(fn)
	}
	return nil
}

func origin(fn *types.Func) *types.Func {
	if fn == nil {
		return nil
	}
	return fn.Origin()
}

// escapingUses marks a worker value that is used other than as a method
// receiver, a call argument, or the target of an assignment: stored in a
// field, aliased to another variable, returned, captured in a literal. Such a
// worker may have registrations we never see.
func (p *pkgState) escapingUses(file *ast.File) {
	ok := map[*ast.Ident]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.CallExpr:
			// A method called on the worker is fine; a method value taken from
			// it (f := w.RegisterActivity) could register anything later.
			if sel, isSel := ast.Unparen(node.Fun).(*ast.SelectorExpr); isSel {
				if id, isID := sel.X.(*ast.Ident); isID {
					ok[id] = true
				}
			}
			for _, arg := range node.Args {
				if id, isID := ast.Unparen(arg).(*ast.Ident); isID {
					ok[id] = true
				}
			}
		case *ast.AssignStmt:
			for _, lhs := range node.Lhs {
				if id, isID := lhs.(*ast.Ident); isID {
					ok[id] = true
				}
			}
		}
		return true
	})
	ast.Inspect(file, func(n ast.Node) bool {
		id, isID := n.(*ast.Ident)
		if !isID || ok[id] {
			return true
		}
		if _, def := p.pass.TypesInfo.Defs[id]; def {
			return true
		}
		if obj := p.workerObj(id); obj != nil {
			p.note(obj)
			p.escapes[obj] = true
		}
		return true
	})
}

// registration resolves one Register* call into the names it registers.
func (p *pkgState) registration(call *ast.CallExpr, label string, m method, blocks []ast.Node) *reg {
	r := &reg{
		kind:    m.kind,
		dynamic: m.dynamic,
		label:   label,
		pos:     call.Pos(),
		node:    call,
		blocks:  blocks,
		where:   p.where(call.Pos()),
	}
	if m.dynamic || len(call.Args) == 0 {
		r.opaque = true
		r.display = label
		return r
	}
	target := call.Args[0]
	r.display = types.ExprString(target)

	prefix := ""
	if m.withOptions && len(call.Args) > 1 {
		name, noCheck, ok := registerOptions(p.pass, call.Args[1])
		if !ok {
			r.opaque = true
			return r
		}
		prefix, r.noCheck = name, noCheck
	}

	names, ok := targetNames(p.pass, target, m.kind, prefix)
	if !ok {
		r.opaque = true
		return r
	}
	r.names = names
	if fn := funcObj(p.pass, ast.Unparen(target)); fn != nil {
		r.fn = fn
		if prefix != "" {
			r.extra = []string{fn.Name()} // the SDK aliases the function's own name
		}
		p.fixInfo(r, ast.Unparen(target), fn)
	}
	return r
}

// fixInfo records how a suggested fix could reach a sibling of this target:
// through the same receiver value, or the same package qualifier.
func (p *pkgState) fixInfo(r *reg, target ast.Expr, fn *types.Func) {
	sel, ok := target.(*ast.SelectorExpr)
	if !ok {
		return
	}
	r.targetPkg = fn.Pkg().Path()
	r.recvKey, r.pkgPath = fixKey(fn)
	if s := p.pass.TypesInfo.Selections[sel]; s != nil && s.Kind() != types.MethodVal {
		return // a method expression has no value to reuse
	}
	if !plainPath(sel.X) {
		return // reusing a call or index expression would build another value
	}
	r.fixBase = types.ExprString(sel.X)
}

// plainPath reports whether expr is an identifier or a chain of field
// selections on one, safe to repeat in a new statement.
func plainPath(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.Ident:
		return true
	case *ast.SelectorExpr:
		return plainPath(e.X)
	}
	return false
}

// targetNames returns the names the SDK registers for a target, mirroring
// getFunctionName: a function or method registers its bare name (the receiver
// and package are dropped, so a.Run and b.Run collide), a pointer to a struct
// registers each exported method, and RegisterOptions.Name replaces a
// function's name or prefixes each struct method. A function literal registers
// a compiler-generated name nothing else can collide with.
func targetNames(pass *analysis.Pass, expr ast.Expr, k kind, name string) ([]string, bool) {
	expr = ast.Unparen(expr)
	if _, ok := expr.(*ast.FuncLit); ok {
		return nil, true
	}
	if fn := funcObj(pass, expr); fn != nil {
		if name != "" {
			return []string{name}, true
		}
		return []string{fn.Name()}, true
	}
	if k != kindActivity {
		return nil, false
	}
	methods, ok := structMethods(pass.TypesInfo.TypeOf(expr))
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(methods))
	for _, m := range methods {
		out = append(out, name+m)
	}
	return out, true
}

// funcObj returns the function or method a target expression names: a
// function, a qualified function, a method value or a method expression.
func funcObj(pass *analysis.Pass, expr ast.Expr) *types.Func {
	switch e := expr.(type) {
	case *ast.Ident:
		fn, _ := pass.TypesInfo.Uses[e].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		if sel := pass.TypesInfo.Selections[e]; sel != nil {
			if sel.Kind() == types.FieldVal {
				return nil // a func-typed field: its value is unknown
			}
			fn, _ := sel.Obj().(*types.Func)
			return fn
		}
		fn, _ := pass.TypesInfo.Uses[e.Sel].(*types.Func)
		return fn
	}
	return nil
}

// structMethods returns the exported activity methods registered by passing a
// pointer to a struct: the method set of *T, promoted methods included, as the
// SDK walks it with reflect. Methods without a valid activity shape are left
// out; the SDK either panics on them or skips them.
func structMethods(t types.Type) ([]string, bool) {
	ptr, ok := t.Underlying().(*types.Pointer)
	if !ok {
		return nil, false
	}
	if _, ok := ptr.Elem().Underlying().(*types.Struct); !ok {
		return nil, false
	}
	set := types.NewMethodSet(t)
	var out []string
	for i := 0; i < set.Len(); i++ {
		fn := set.At(i).Obj().(*types.Func)
		if fn.Exported() && validActivity(fn.Type().(*types.Signature)) && !takesWorkflowContext(fn) {
			out = append(out, fn.Name())
		}
	}
	return out, true
}

// takesWorkflowContext reports a method whose first parameter is a
// workflow.Context: a workflow living on the struct. The SDK rejects it as an
// activity, and skips it under SkipInvalidStructFunctions, so it registers no
// activity name.
func takesWorkflowContext(fn *types.Func) bool {
	params := fn.Type().(*types.Signature).Params()
	return params.Len() > 0 && temporalsdk.IsWorkflowContext(params.At(0).Type())
}

// validActivity mirrors the SDK's result check: an activity returns error, or
// a value and error.
func validActivity(sig *types.Signature) bool {
	res := sig.Results()
	if res.Len() < 1 || res.Len() > 2 {
		return false
	}
	return types.Identical(res.At(res.Len()-1).Type(), types.Universe.Lookup("error").Type())
}

// registerOptions reads Name and DisableAlreadyRegisteredCheck from a
// RegisterOptions composite literal. ok is false when the options aren't a
// keyed literal or Name isn't a constant. A DisableAlreadyRegisteredCheck that
// isn't a constant false counts as set, so an unknown flag never reports.
func registerOptions(pass *analysis.Pass, expr ast.Expr) (name string, noCheck, ok bool) {
	lit, isLit := ast.Unparen(expr).(*ast.CompositeLit)
	if !isLit {
		return "", false, false
	}
	for _, elt := range lit.Elts {
		kv, isKV := elt.(*ast.KeyValueExpr)
		if !isKV {
			return "", false, false
		}
		key := kv.Key.(*ast.Ident) // a struct literal's keys are field names
		val := pass.TypesInfo.Types[kv.Value].Value
		switch key.Name {
		case "Name":
			if val == nil || val.Kind() != constant.String {
				return "", false, false
			}
			name = constant.StringVal(val)
		case "DisableAlreadyRegisteredCheck":
			noCheck = val == nil || constant.BoolVal(val)
		}
	}
	return name, noCheck, true
}

// where renders a position as "dir/file.go:line": short enough for a message,
// unambiguous enough to find.
func (p *pkgState) where(pos token.Pos) string {
	return shortPos(p.pass.Fset.Position(pos))
}

func shortPos(pos token.Position) string {
	dir := filepath.Base(filepath.Dir(pos.Filename))
	return dir + "/" + filepath.Base(pos.Filename) + ":" + strconv.Itoa(pos.Line)
}

func quote(s string) string { return strconv.Quote(s) }

func pluralMore(n int) string {
	if n == 1 {
		return " (and 1 more name)"
	}
	return fmt.Sprintf(" (and %d more names)", n)
}
