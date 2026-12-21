package workflowid

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"time"

	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/temporalsdk"
	"golang.org/x/tools/go/analysis"
)

const (
	uuidPkg    = "github.com/google/uuid"
	timePkg    = "time"
	fmtPkg     = "fmt"
	strconvPkg = "strconv"
	stringsPkg = "strings"
)

// idFieldInfo describes the ID field of one options type.
type idFieldInfo struct {
	typeName    string // the SDK options struct
	publicPkg   string // the package that re-exports it
	name        string // the field the ID is set through
	display     string
	consequence string
	derive      string
	// replaySafeNow: workflow.Now is not a problem for this field (see childID).
	replaySafeNow bool
	// calendarBucket: a coarse calendar field of a time is a deliberate bucket
	// for this field (see startID).
	calendarBucket bool
}

var (
	startID = idFieldInfo{
		typeName:    "StartWorkflowOptions",
		publicPkg:   temporalsdk.ClientPkg,
		name:        "ID",
		display:     "StartWorkflowOptions.ID",
		consequence: "a retried start never deduplicates",
		derive:      "the request",
		// "statement-2026" deduplicates every start within the year on
		// purpose. A child ID gets no such pass: any wall-clock value can
		// differ on replay.
		calendarBucket: true,
	}
	// A child ID from uuid or time.Now differs when the parent replays, and
	// the SDK looks the child command up by that ID, so replay fails. A
	// workflow.Now ID is replay-safe and changes per parent run exactly like
	// the SDK's default child ID (run ID + sequence), so it is not reported.
	childID = idFieldInfo{
		typeName:      "ChildWorkflowOptions",
		publicPkg:     temporalsdk.WorkflowPkg,
		name:          "WorkflowID",
		display:       "ChildWorkflowOptions.WorkflowID",
		consequence:   "it differs when the parent replays and the worker fails with a non-determinism error",
		derive:        "the workflow input, or leave it empty for the SDK default",
		replaySafeNow: true,
	}
)

// idField reports which ID field t (an options value, a pointer to one, or a
// type defined from one) carries. It compares struct identity against the
// declaration in the fields' own package: the SDK declares both option
// structs in its internal package and re-exports them as aliases, so that is
// where they resolve; the public path is accepted too in case a release
// declares one there directly.
func idField(t types.Type) (idFieldInfo, bool) {
	st, ok := temporalsdk.Deref(types.Unalias(t)).Underlying().(*types.Struct)
	if !ok || st.NumFields() == 0 {
		return idFieldInfo{}, false
	}
	pkg := st.Field(0).Pkg()
	for _, f := range []idFieldInfo{startID, childID} {
		if pkg.Path() != temporalsdk.InternalPkg && pkg.Path() != f.publicPkg {
			continue
		}
		if obj := pkg.Scope().Lookup(f.typeName); obj != nil && types.Identical(obj.Type().Underlying(), st) {
			return f, true
		}
	}
	return idFieldInfo{}, false
}

// randomSources are the uuid constructors whose result differs on every call:
// random (v4), and time-based (v1, v6, v7). NewMD5/NewSHA1 are deterministic,
// so they are the fix rather than the bug.
var randomSources = map[string]bool{
	"New": true, "NewString": true, "NewRandom": true,
	"NewUUID": true, "NewV6": true, "NewV7": true,
}

// formatFuncs are the fmt functions whose result carries every argument.
var formatFuncs = map[string]bool{
	"Sprintf": true, "Sprint": true, "Sprintln": true,
	"Appendf": true, "Append": true, "Appendln": true,
}

// stringFuncs are the strings functions whose result carries their arguments.
var stringFuncs = map[string]bool{
	"Join": true, "ToUpper": true, "ToLower": true, "ToTitle": true, "Clone": true,
	"Replace": true, "ReplaceAll": true, "Repeat": true,
	"TrimSpace": true, "Trim": true, "TrimLeft": true, "TrimRight": true, "TrimPrefix": true, "TrimSuffix": true,
}

// calendarFields are time.Time accessors coarse enough to be a deliberate
// bucket (one run per year, day or hour) rather than a per-call value. See
// bucket for the layouts and durations that count too.
var calendarFields = map[string]bool{
	"Year": true, "Month": true, "Day": true, "YearDay": true, "ISOWeek": true,
	"Weekday": true, "Hour": true, "Location": true,
}

// bucketKind says whether a time.Time method keeps only a deliberate,
// coarse bucket of the time it is called on.
type bucketKind int

const (
	notBucketed    bucketKind = iota
	bucketed                  // the result is the bucket
	bucketedBuffer            // the result is the bucket appended to args[0]
)

// bucket classifies a call of the time.Time method name with args (the
// receiver excluded): a coarse calendar field; Format or AppendFormat with a
// constant layout that has no component finer than the hour
// ("2006-01-02", time.DateOnly); Truncate or Round to a constant duration of
// at least an hour. A layout or duration that isn't constant is not a bucket.
func (t *trace) bucket(name string, args []ast.Expr) bucketKind {
	// Every method matched below takes the argument read, so args[i] exists.
	constArg := func(i int) constant.Value { return t.pass.TypesInfo.Types[args[i]].Value }
	switch name {
	case "Format", "AppendFormat":
		i, kind := 0, bucketed
		if name == "AppendFormat" {
			i, kind = 1, bucketedBuffer
		}
		if v := constArg(i); v != nil && v.Kind() == constant.String && coarseLayout(constant.StringVal(v)) {
			return kind
		}
	case "Truncate", "Round":
		if v := constArg(0); v != nil && v.Kind() == constant.Int {
			if d, exact := constant.Int64Val(v); exact && d >= int64(time.Hour) {
				return bucketed
			}
		}
	default:
		if calendarFields[name] {
			return bucketed
		}
	}
	return notBucketed
}

// coarseLayout reports whether a time layout has no minute, second or
// fractional-second component. Rather than re-implementing the layout
// tokenizer, it asks the time package: two times that differ only below the
// hour must format identically. A literal digit the tokenizer reads as a
// minute or second verb ("v4-2006") makes the layout fine-grained, which
// keeps the call reported.
func coarseLayout(layout string) bool {
	base := time.Date(2009, time.November, 10, 23, 0, 0, 0, time.UTC)
	want := base.Format(layout)
	for _, d := range []time.Duration{59 * time.Minute, 59 * time.Second, 999999999} {
		if base.Add(d).Format(layout) != want {
			return false
		}
	}
	return true
}

// trace follows one ID value back to a source.
type trace struct {
	*scope
	field idFieldInfo
	seen  map[types.Object]bool // breaks cycles between locals
}

// source returns the random or time-based call value is built from ("" if
// none) and, when it was reached through a local variable, that variable's
// name.
func (t *trace) source(value ast.Expr) (src, via string) {
	switch e := ast.Unparen(value).(type) {
	case *ast.Ident:
		obj := t.pass.TypesInfo.Uses[e]
		rhs, ok := t.locals[obj]
		if !ok || t.seen[obj] {
			return "", ""
		}
		t.seen[obj] = true
		if src, _ := t.source(rhs); src != "" {
			return src, e.Name
		}
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			return t.first(e.X, e.Y)
		}
	case *ast.CompositeLit: // []string{...} handed to strings.Join or fmt
		elts := make([]ast.Expr, len(e.Elts))
		for i, elt := range e.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				elt = kv.Value
			}
			elts[i] = elt
		}
		return t.first(elts...)
	case *ast.CallExpr:
		return t.callSource(e)
	}
	return "", ""
}

func (t *trace) first(exprs ...ast.Expr) (string, string) {
	for _, x := range exprs {
		if src, via := t.source(x); src != "" {
			return src, via
		}
	}
	return "", ""
}

func (t *trace) callSource(call *ast.CallExpr) (string, string) {
	info := t.pass.TypesInfo
	if info.Types[call.Fun].IsType() {
		return t.first(call.Args...) // a conversion keeps its operand's value
	}
	var id *ast.Ident
	switch fun := ast.Unparen(call.Fun).(type) {
	case *ast.SelectorExpr:
		if sel, ok := info.Selections[fun]; ok {
			// A method on a random or time-based value (.String(), .Unix(),
			// .Format(...)) still varies with it, unless it keeps only a
			// coarse calendar field. A func-valued field's result has nothing
			// to do with its struct. A method expression (uuid.UUID.String(x))
			// takes the receiver as its first argument.
			fn, isMethod := sel.Obj().(*types.Func)
			if !isMethod {
				return "", ""
			}
			args := call.Args
			if sel.Kind() == types.MethodExpr {
				args = args[1:]
			}
			if t.field.calendarBucket && temporalsdk.IsReceiver(fn, timePkg, "Time") {
				switch t.bucket(fn.Name(), args) {
				case bucketed:
					return "", ""
				case bucketedBuffer: // AppendFormat keeps whatever its buffer holds
					return t.source(args[0])
				}
			}
			if sel.Kind() == types.MethodExpr {
				return t.first(call.Args...)
			}
			return t.source(fun.X)
		}
		id = fun.Sel
	case *ast.Ident:
		id = fun
	default:
		return "", ""
	}
	fn, ok := info.Uses[id].(*types.Func)
	if !ok {
		return "", ""
	}
	name := fn.Name()
	switch path := fn.Pkg().Path(); {
	case path == uuidPkg && randomSources[name]:
		return "uuid." + name, ""
	case path == uuidPkg && name == "Must":
		return t.first(call.Args...)
	case path == timePkg && name == "Now",
		path == temporalsdk.WorkflowPkg && name == "Now" && !t.field.replaySafeNow:
		return fn.Pkg().Name() + ".Now", ""
	case path == fmtPkg && formatFuncs[name], path == stringsPkg && stringFuncs[name], path == strconvPkg:
		return t.first(call.Args...)
	}
	return "", ""
}

// singleAssigned maps each variable declared in body that is assigned exactly
// once to the expression assigned. A variable declared without a value and set
// once later counts as assigned once; in a two-value assignment from one call
// (id, err := uuid.NewRandom()) the first variable maps to the call. One that
// may change behind our back (address taken, pointer-receiver method called on
// it) is left out.
func singleAssigned(pass *analysis.Pass, body *ast.BlockStmt) map[types.Object]ast.Expr {
	count := map[types.Object]int{}
	rhs := map[types.Object]ast.Expr{}
	local := func(id *ast.Ident) types.Object {
		obj := pass.TypesInfo.ObjectOf(id)
		if v, ok := obj.(*types.Var); !ok || v.Pos() < body.Pos() || v.Pos() >= body.End() {
			return nil
		}
		return obj
	}
	note := func(lhs ast.Expr, value ast.Expr) {
		id, ok := ast.Unparen(lhs).(*ast.Ident)
		if !ok {
			return
		}
		if obj := local(id); obj != nil {
			count[obj]++
			rhs[obj] = value
		}
	}
	// assign notes lhs = values, where values is one-to-one with lhs or a
	// single call whose first result goes to lhs[0].
	assign := func(lhs []ast.Expr, values []ast.Expr) {
		for i, l := range lhs {
			var value ast.Expr
			switch {
			case len(values) == len(lhs):
				value = values[i]
			case i == 0 && len(values) == 1 && len(lhs) == 2:
				if call, ok := values[0].(*ast.CallExpr); ok {
					value = call
				}
			}
			note(l, value)
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			if n.Tok == token.ASSIGN || n.Tok == token.DEFINE {
				assign(n.Lhs, n.Rhs)
			} else {
				assign(n.Lhs, nil)
			}
		case *ast.ValueSpec:
			if len(n.Values) > 0 {
				lhs := make([]ast.Expr, len(n.Names))
				for i, name := range n.Names {
					lhs[i] = name
				}
				assign(lhs, n.Values)
			}
		case *ast.IncDecStmt:
			note(n.X, nil)
		case *ast.RangeStmt:
			if n.Key != nil {
				note(n.Key, nil)
			}
			if n.Value != nil {
				note(n.Value, nil)
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				note(n.X, nil)
			}
		case *ast.SelectorExpr:
			// t.UnmarshalJSON(b) on a value t takes its address implicitly.
			if sel, ok := pass.TypesInfo.Selections[n]; ok && sel.Kind() == types.MethodVal && !sel.Indirect() {
				recv := sel.Obj().Type().(*types.Signature).Recv().Type()
				if _, ptrRecv := recv.(*types.Pointer); ptrRecv {
					if _, ptrOperand := pass.TypesInfo.TypeOf(n.X).Underlying().(*types.Pointer); !ptrOperand {
						note(n.X, nil)
					}
				}
			}
		}
		return true
	})
	out := map[types.Object]ast.Expr{}
	for obj, n := range count {
		if n == 1 && rhs[obj] != nil {
			out[obj] = rhs[obj]
		}
	}
	return out
}
