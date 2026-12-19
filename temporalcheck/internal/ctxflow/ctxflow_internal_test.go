package ctxflow

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/temporalsdk"
)

// workflowSrc is the slice of the workflow package the walker matches: the
// helpers and Execute* functions, declared under the SDK's import path.
const workflowSrc = `package workflow

type Context interface{ Done() }
type ActivityOptions struct{ HeartbeatTimeout int }
type LocalActivityOptions struct{ StartToCloseTimeout int }
type ChildWorkflowOptions struct{ WorkflowID string }
type Future interface{ Get(Context, any) error }

func WithActivityOptions(ctx Context, o ActivityOptions) Context           { return ctx }
func WithLocalActivityOptions(ctx Context, o LocalActivityOptions) Context { return ctx }
func WithChildOptions(ctx Context, o ChildWorkflowOptions) Context         { return ctx }
func WithValue(ctx Context, k, v any) Context                              { return ctx }
func WithWorkflowID(ctx Context, id string) Context                        { return ctx }
func WithHeartbeatTimeout(ctx Context, d int) Context                      { return ctx }
func ExecuteActivity(ctx Context, a any, args ...any) Future               { return nil }
func ExecuteLocalActivity(ctx Context, a any, args ...any) Future          { return nil }
func ExecuteChildWorkflow(ctx Context, w any, args ...any) Future          { return nil }
func Now(ctx Context) int                                                  { return 0 }
`

type importerFunc func(path string) (*types.Package, error)

func (f importerFunc) Import(path string) (*types.Package, error) { return f(path) }

// check type-checks src against workflowSrc and returns a pass over it.
func check(t *testing.T, src string) *analysis.Pass {
	t.Helper()
	fset := token.NewFileSet()
	wfFile, err := parser.ParseFile(fset, "workflow.go", workflowSrc, 0)
	if err != nil {
		t.Fatal(err)
	}
	wf, err := (&types.Config{}).Check(temporalsdk.WorkflowPkg, fset, []*ast.File{wfFile}, nil)
	if err != nil {
		t.Fatal(err)
	}
	file, err := parser.ParseFile(fset, "src.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	std := importer.Default()
	conf := &types.Config{Importer: importerFunc(func(path string) (*types.Package, error) {
		if path == temporalsdk.WorkflowPkg {
			return wf, nil
		}
		return std.Import(path)
	})}
	info := &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{},
		Defs:  map[*ast.Ident]types.Object{},
		Uses:  map[*ast.Ident]types.Object{},
	}
	pkg, err := conf.Check("src", fset, []*ast.File{file}, info)
	if err != nil {
		t.Fatal(err)
	}
	return &analysis.Pass{Fset: fset, Files: []*ast.File{file}, Pkg: pkg, TypesInfo: info}
}

// walkAll runs Walk over every function in the pass and renders each visit as
// "line Func: known set=.. last=.. opts=[..]".
func walkAll(pass *analysis.Pass) []string {
	var out []string
	for _, decl := range pass.Files[0].Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		Walk(pass, fn.Body, func(ex Exec) {
			line := pass.Fset.Position(ex.Call.Pos()).Line
			if !ex.Known {
				out = append(out, fmt.Sprintf("%d %s: unknown", line, ex.Func.Name()))
				return
			}
			var opts []string
			for _, o := range ex.Ctx.Opts {
				if o == nil {
					opts = append(opts, "-")
					continue
				}
				opts = append(opts, types.ExprString(o))
			}
			out = append(out, fmt.Sprintf("%d %s: set=%03b last=%d inline=%v opts=[%s]",
				line, ex.Func.Name(), ex.Ctx.Set, ex.Ctx.Last, ex.Inline, strings.Join(opts, " ")))
		})
	}
	return out
}

// TestWalk pins what the walker reports per Execute* call: the kinds and the
// options expression applied along a straight-line chain (inline helpers
// included), the bail to unknown on a parameter, an opaque or multi-value
// reassignment, a non-variable context, closure capture and a context assigned
// inside any control-flow construct, while a call inside a branch still sees
// the state before it.
func TestWalk(t *testing.T) {
	src := `package src

import (
	"time"

	wf "go.temporal.io/sdk/workflow"
)

var shared = wf.ActivityOptions{HeartbeatTimeout: 1}

func pair(ctx wf.Context) (wf.Context, wf.ActivityOptions) { return ctx, shared }

func straight(ctx wf.Context) {
	ctx = wf.WithActivityOptions(ctx, shared)
	wf.ExecuteActivity(ctx, "A")
	lctx := wf.WithLocalActivityOptions(ctx, wf.LocalActivityOptions{})
	f := wf.ExecuteLocalActivity(lctx, "L")
	_ = f
	wf.ExecuteActivity(wf.WithActivityOptions(lctx, wf.ActivityOptions{HeartbeatTimeout: 2}), "B")
	wf.ExecuteActivity(wf.WithActivityOptions(pair(ctx)), "C")
	wf.ExecuteChildWorkflow(ctx, "W")
	{
		wf.ExecuteActivity(ctx, "D")
	}
done:
	wf.ExecuteActivity(ctx, "E")
	if false {
		goto done
	}
}

func opaque(ctx wf.Context, other wf.Context) {
	wf.ExecuteActivity(ctx, "param")
	ctx = wf.WithActivityOptions(ctx, shared)
	ctx = wf.WithValue(ctx, "k", "v")
	wf.ExecuteActivity(ctx, "reset")
	ctx = wf.WithActivityOptions(ctx, shared)
	ctx, other = other, ctx
	wf.ExecuteActivity(ctx, "multi")
	wf.ExecuteActivity(wf.WithValue(ctx, "k", "v"), "call")
	var arr [1]wf.Context
	arr[0] = wf.WithActivityOptions(ctx, shared)
	wf.ExecuteActivity(arr[0], "field")
	captured := wf.WithActivityOptions(ctx, shared)
	func() { captured = other; arr[0] = other }()
	wf.ExecuteActivity(captured, "captured")
	go func() { wf.ExecuteActivity(other, "lit") }()
}

func branches(ctx wf.Context, n int, ch chan int, x any) {
	ctx = wf.WithActivityOptions(ctx, shared)
	if c2 := wf.WithChildOptions(ctx, wf.ChildWorkflowOptions{}); wf.Now(c2) > 0 {
		wf.ExecuteActivity(ctx, "if")
		ctx = wf.WithLocalActivityOptions(ctx, wf.LocalActivityOptions{})
	} else {
		wf.ExecuteActivity(ctx, "else")
	}
	wf.ExecuteActivity(ctx, "after-if")

	ctx = wf.WithActivityOptions(ctx, shared)
	for i := 0; i < n; i++ {
		wf.ExecuteActivity(ctx, "for")
	}
	wf.ExecuteActivity(ctx, "after-for")
	for {
		break
	}
	for range ch {
		wf.ExecuteActivity(ctx, "range")
		ctx = wf.WithActivityOptions(ctx, shared)
	}
	wf.ExecuteActivity(ctx, "after-range")

	ctx = wf.WithActivityOptions(ctx, shared)
	switch d := time.Duration(n); d {
	case 1:
		wf.ExecuteActivity(ctx, "case")
	}
	switch z := 1; y := x.(type) {
	case int:
		_, _ = y, z
		wf.ExecuteActivity(ctx, "type-case")
		ctx = wf.WithActivityOptions(ctx, shared)
	}
	wf.ExecuteActivity(ctx, "after-switch")

	ctx = wf.WithActivityOptions(ctx, shared)
	select {
	case v := <-ch:
		_ = v
		wf.ExecuteActivity(ctx, "select")
	default:
		ctx = wf.WithActivityOptions(ctx, shared)
	}
	wf.ExecuteActivity(ctx, "after-select")
}
`
	got := walkAll(check(t, src))
	want := []string{
		"15 ExecuteActivity: set=001 last=0 inline=false opts=[shared - -]",
		"17 ExecuteLocalActivity: set=011 last=1 inline=false opts=[shared wf.LocalActivityOptions{} -]",
		"19 ExecuteActivity: set=011 last=0 inline=true opts=[wf.ActivityOptions{…} wf.LocalActivityOptions{} -]",
		"20 ExecuteActivity: set=001 last=0 inline=true opts=[- - -]",
		"21 ExecuteChildWorkflow: set=001 last=0 inline=false opts=[shared - -]",
		"23 ExecuteActivity: set=001 last=0 inline=false opts=[shared - -]",
		"26 ExecuteActivity: set=001 last=0 inline=false opts=[shared - -]",
		"33 ExecuteActivity: unknown",
		"36 ExecuteActivity: unknown",
		"39 ExecuteActivity: unknown",
		"40 ExecuteActivity: unknown",
		"43 ExecuteActivity: unknown",
		"46 ExecuteActivity: unknown",
		"53 ExecuteActivity: set=001 last=0 inline=false opts=[shared - -]",
		"56 ExecuteActivity: set=001 last=0 inline=false opts=[shared - -]",
		"58 ExecuteActivity: unknown",
		"62 ExecuteActivity: set=001 last=0 inline=false opts=[shared - -]",
		"64 ExecuteActivity: set=001 last=0 inline=false opts=[shared - -]",
		"69 ExecuteActivity: unknown",
		"72 ExecuteActivity: unknown",
		"77 ExecuteActivity: set=001 last=0 inline=false opts=[shared - -]",
		"82 ExecuteActivity: set=001 last=0 inline=false opts=[shared - -]",
		"85 ExecuteActivity: unknown",
		"91 ExecuteActivity: set=001 last=0 inline=false opts=[shared - -]",
		"95 ExecuteActivity: unknown",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("Walk visits:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestWalkLoops: a context reassigned later in a loop, or between a label and a
// goto that jumps back to it or over the assignment, is unknown where an
// earlier iteration or the jump may have changed it; one assigned before the
// loop or outside the jump stays known.
func TestWalkLoops(t *testing.T) {
	src := `package src

import wf "go.temporal.io/sdk/workflow"

var hb, plain = wf.ActivityOptions{HeartbeatTimeout: 1}, wf.ActivityOptions{}

func loops(ctx wf.Context, items []int) {
	var c wf.Context
	for c = wf.WithActivityOptions(ctx, hb); len(items) > 0; c = wf.WithActivityOptions(ctx, plain) {
		wf.ExecuteActivity(c, "post")
	}
	c = wf.WithActivityOptions(ctx, hb)
	for range items {
		wf.ExecuteActivity(c, "body")
		c = wf.WithActivityOptions(ctx, plain)
		wf.ExecuteActivity(c, "after")
	}
	c = wf.WithActivityOptions(ctx, hb)
	for _, c = range []wf.Context{ctx} {
		wf.ExecuteActivity(c, "value")
	}
	c = wf.WithActivityOptions(ctx, hb)
	for range items {
		wf.ExecuteActivity(c, "untouched")
	}
}

func jumps(ctx wf.Context, n int) {
	c := wf.WithActivityOptions(ctx, hb)
again:
	wf.ExecuteActivity(c, "back")
	c = wf.WithActivityOptions(ctx, plain)
	if n > 0 {
		n--
		goto again
	}
	c = wf.WithActivityOptions(ctx, hb)
	if n == 0 {
		goto skip
	}
	c = wf.WithActivityOptions(ctx, plain)
skip:
	wf.ExecuteActivity(c, "forward")
	d := wf.WithActivityOptions(ctx, hb)
done:
	wf.ExecuteActivity(d, "outside")
	if n < 0 {
		goto done
	}
}
`
	got := walkAll(check(t, src))
	want := []string{
		"10 ExecuteActivity: unknown",
		"14 ExecuteActivity: unknown",
		"16 ExecuteActivity: set=001 last=0 inline=false opts=[plain - -]",
		"20 ExecuteActivity: unknown",
		"24 ExecuteActivity: set=001 last=0 inline=false opts=[hb - -]",
		"31 ExecuteActivity: unknown",
		"43 ExecuteActivity: unknown",
		"46 ExecuteActivity: set=001 last=0 inline=false opts=[hb - -]",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("Walk visits:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestWalkFieldHelpers: a single-field helper on a tracked context keeps the
// options of the kinds it doesn't touch and applies its own kind without an
// options expression; on a parameter context it leaves the context unknown.
func TestWalkFieldHelpers(t *testing.T) {
	src := `package src

import wf "go.temporal.io/sdk/workflow"

var hb = wf.ActivityOptions{HeartbeatTimeout: 1}

func fields(ctx wf.Context) {
	c := wf.WithActivityOptions(ctx, hb)
	c = wf.WithWorkflowID(c, "id")
	wf.ExecuteActivity(c, "kept")
	wf.ExecuteChildWorkflow(c, "child")
	c = wf.WithHeartbeatTimeout(c, 2)
	wf.ExecuteActivity(c, "changed")
	wf.ExecuteActivity(wf.WithWorkflowID(wf.WithActivityOptions(ctx, hb), "id"), "nested")
	p := wf.WithWorkflowID(ctx, "id")
	wf.ExecuteActivity(p, "param")
	wf.ExecuteActivity(wf.WithWorkflowID(ctx, "id"), "inline-param")
}
`
	got := walkAll(check(t, src))
	want := []string{
		"10 ExecuteActivity: set=101 last=2 inline=false opts=[hb - -]",
		"11 ExecuteChildWorkflow: set=101 last=2 inline=false opts=[hb - -]",
		"13 ExecuteActivity: set=101 last=0 inline=false opts=[- - -]",
		"14 ExecuteActivity: set=101 last=2 inline=false opts=[hb - -]",
		"16 ExecuteActivity: unknown",
		"17 ExecuteActivity: unknown",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("Walk visits:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestWalkDotImport: a dot-imported workflow package is matched like a
// qualified one; a local function that only shares a name is not.
func TestWalkDotImport(t *testing.T) {
	src := `package src

import . "go.temporal.io/sdk/workflow"

var shared = ActivityOptions{HeartbeatTimeout: 1}

func local(ctx Context, a any) {}

func dot(ctx Context) {
	ctx = WithActivityOptions(ctx, shared)
	ExecuteActivity(ctx, "A")
	local(ctx, "B")
	ExecuteActivity(WithActivityOptions(ctx, ActivityOptions{}), "C")
}
`
	got := walkAll(check(t, src))
	want := []string{
		"11 ExecuteActivity: set=001 last=0 inline=false opts=[shared - -]",
		"13 ExecuteActivity: set=001 last=0 inline=true opts=[ActivityOptions{} - -]",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("Walk visits:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestKindSet: each kind has its own bit.
func TestKindSet(t *testing.T) {
	var s KindSet
	for _, k := range []Kind{Activity, LocalActivity, Child} {
		if s.Has(k) {
			t.Errorf("empty KindSet should not contain kind %d", k)
		}
		s |= k.Bit()
		if !s.Has(k) {
			t.Errorf("KindSet should contain kind %d after setting its bit", k)
		}
	}
}

// TestAssignTargets: every assignment form yields its targets.
func TestAssignTargets(t *testing.T) {
	x := &ast.Ident{Name: "x"}
	y := &ast.Ident{Name: "y"}
	tests := []struct {
		name string
		node ast.Node
		want int
	}{
		{"assign", &ast.AssignStmt{Lhs: []ast.Expr{x, y}}, 2},
		{"incdec", &ast.IncDecStmt{X: x}, 1},
		{"range key+value", &ast.RangeStmt{Key: x, Value: y}, 2},
		{"range none", &ast.RangeStmt{}, 0},
		{"other", &ast.ExprStmt{X: &ast.BasicLit{Kind: token.INT, Value: "1"}}, 0},
	}
	for _, tt := range tests {
		if got := AssignTargets(tt.node); len(got) != tt.want {
			t.Errorf("AssignTargets(%s) = %d targets, want %d", tt.name, len(got), tt.want)
		}
	}
}
