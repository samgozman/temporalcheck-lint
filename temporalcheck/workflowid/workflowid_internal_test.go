package workflowid

import (
	"go/ast"
	"go/token"
	"go/types"
	"testing"

	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/temporalsdk"
)

// TestInvalidAllowIn: a pattern that doesn't compile fails the run instead of
// silently allowing everything or nothing.
func TestInvalidAllowIn(t *testing.T) {
	a := NewAnalyzer(Settings{Enabled: true, AllowIn: []string{"ok", "("}})
	if _, err := a.Run(nil); err == nil {
		t.Fatal("Run accepted an invalid AllowIn pattern")
	}
}

// TestIDFieldPublicPath: an options struct declared directly in its public
// package (not aliased from internal) is still recognized, but only in that
// package.
func TestIDFieldPublicPath(t *testing.T) {
	declare := func(path, name, field string) types.Type {
		pkg := types.NewPackage(path, "p")
		st := types.NewStruct([]*types.Var{types.NewField(token.NoPos, pkg, field, types.Typ[types.String], false)}, nil)
		tn := types.NewTypeName(token.NoPos, pkg, name, nil)
		pkg.Scope().Insert(tn)
		return types.NewNamed(tn, st, nil)
	}
	if f, ok := idField(declare(temporalsdk.ClientPkg, "StartWorkflowOptions", "ID")); !ok || f.name != "ID" {
		t.Fatalf("client.StartWorkflowOptions: got %+v, %v", f, ok)
	}
	if f, ok := idField(types.NewPointer(declare(temporalsdk.WorkflowPkg, "ChildWorkflowOptions", "WorkflowID"))); !ok || f.name != "WorkflowID" {
		t.Fatalf("*workflow.ChildWorkflowOptions: got %+v, %v", f, ok)
	}
	if f, ok := idField(declare(temporalsdk.ClientPkg, "ChildWorkflowOptions", "WorkflowID")); ok {
		t.Fatalf("client.ChildWorkflowOptions: got %+v, want no match", f)
	}
}

// TestFuncName: AllowIn sees a function by name and a method as "Type.Method",
// whatever the receiver's pointer or type parameters; an unnamed receiver type
// falls back to the method name.
func TestFuncName(t *testing.T) {
	recv := func(x ast.Expr) *ast.FieldList { return &ast.FieldList{List: []*ast.Field{{Type: x}}} }
	id := ast.NewIdent
	for _, tc := range []struct {
		recv *ast.FieldList
		want string
	}{
		{nil, "Run"},
		{&ast.FieldList{}, "Run"},
		{recv(id("Batch")), "Batch.Run"},
		{recv(&ast.StarExpr{X: &ast.IndexExpr{X: id("Batch"), Index: id("T")}}), "Batch.Run"},
		{recv(&ast.IndexListExpr{X: id("Pair"), Indices: []ast.Expr{id("K"), id("V")}}), "Pair.Run"},
		{recv(&ast.SelectorExpr{X: id("x"), Sel: id("Y")}), "Run"},
	} {
		if got := funcName(&ast.FuncDecl{Recv: tc.recv, Name: id("Run")}); got != tc.want {
			t.Errorf("funcName = %q, want %q", got, tc.want)
		}
	}
}

// TestCoarseLayout pins which layouts count as a deliberate bucket: no
// component finer than the hour, as the time package itself tokenizes them.
func TestCoarseLayout(t *testing.T) {
	tests := []struct {
		layout string
		want   bool
	}{
		{"2006-01-02", true},
		{"2006", true},
		{"20060102", true},
		{"2006-01-02T15", true},       // the hour verb 15 contains a 5
		{"Jan _2 2006 3PM MST", true}, // hour, AM/PM and zone are not finer
		{"Monday 002 -07:00", true},   // weekday, day of year, zone offset
		{"report", true},              // no time component at all
		{"2006-01-02T15:04", false},   // minute
		{"15:04:05", false},           // second
		{"2006-01-02 05", false},      // a literal 05 is the second verb
		{"v4-2006", false},            // a literal 4 is the minute verb
		{"20060102.000", false},       // fraction
		{"20060102.999999999", false}, // trimmed fraction
		{"2006-01-02T15:04:05Z07:00", false},
	}
	for _, tt := range tests {
		if got := coarseLayout(tt.layout); got != tt.want {
			t.Errorf("coarseLayout(%q) = %v, want %v", tt.layout, got, tt.want)
		}
	}
}
