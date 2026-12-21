package registration

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func TestNolintDirective(t *testing.T) {
	tests := []struct {
		name string
		text string
		want bool
	}{
		{"bare nolint", "//nolint", true},
		{"nolint all", "//nolint:all", true},
		{"names temporalcheck", "//nolint:temporalcheck", true},
		{"temporalcheck in a list", "//nolint:gocritic,temporalcheck,godot", true},
		{"temporalcheck with explanation", "//nolint:temporalcheck // intentional", true},
		{"spaces around names", "//nolint: temporalcheck , gocritic", true},
		{"names an analyzer, not the plugin", "//nolint:execargs", false},
		{"other linters only", "//nolint:gocritic,godot", false},
		{"not a nolint", "// nolint is mentioned in prose", false},
		{"lookalike prefix", "//nolintfoo:temporalcheck", false},
		{"plain comment", "// just a comment", false},
		{"block comment", "/* nolint:temporalcheck */", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := nolintDirective(tt.text); got != tt.want {
				t.Errorf("nolintDirective(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}

// parseNolintFile parses src and returns its fset and AST, failing the test on error.
func parseNolintFile(t *testing.T, src string) (*token.FileSet, *ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "src.go", src, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return fset, file
}

func TestNolintCollectAndSuppresses(t *testing.T) {
	const src = `package p

// an ordinary comment that is not a directive
func f() {
	g() //nolint:temporalcheck
	h()
}

func multi(
	x int,
) { //nolint
	_ = x
}
`
	fset, file := parseNolintFile(t, src)
	info := collectNolint(fset, file)

	// Locate the three calls by name.
	calls := map[string]ast.Node{}
	ast.Inspect(file, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if id, ok := call.Fun.(*ast.Ident); ok {
				calls[id.Name] = call
			}
		}
		return true
	})

	if !info.suppresses(fset, calls["g"]) {
		t.Error("g() should be suppressed by trailing //nolint:temporalcheck")
	}
	if info.suppresses(fset, calls["h"]) {
		t.Error("h() should not be suppressed")
	}
}

// TestSuppressesLines pins golangci-lint's own rule, measured against
// golangci-lint v2.12.2 and v2.15.0: a directive covers its line, and a directive alone on
// the line above a node starting in the same column covers that node. A
// directive inside a multi-line call (an argument line, the closing line)
// covers that line only, never the call around it.
func TestNolintSuppressesLines(t *testing.T) {
	const src = `package p

func argLine() {
	outer(
		1, //nolint:temporalcheck // meant for the argument
		2,
	)
}

func closingLine() {
	outer(
		1,
	) //nolint:temporalcheck
}

func firstLine() {
	outer( //nolint:temporalcheck
		1,
	)
}

func lineAbove() {
	//nolint:temporalcheck // covers the statement below
	outer(
		1,
	)
	after()
}

//nolint:temporalcheck // covers the whole declaration
func wholeDecl() {
	outer(1)
}

func nested() {
	outer(
		inner(3), //nolint:temporalcheck // meant for the inner call
	)
}

func indented() {
		//nolint:temporalcheck // a different column covers only its own line
	outer(1)
}
`
	fset, file := parseNolintFile(t, src)
	info := collectNolint(fset, file)

	calls := map[string][]*ast.CallExpr{}
	ast.Inspect(file, func(n ast.Node) bool {
		if fd, ok := n.(*ast.FuncDecl); ok {
			ast.Inspect(fd.Body, func(m ast.Node) bool {
				if c, ok := m.(*ast.CallExpr); ok {
					calls[fd.Name.Name] = append(calls[fd.Name.Name], c)
				}
				return true
			})
		}
		return true
	})

	tests := []struct {
		fn   string
		idx  int
		want bool
	}{
		{"argLine", 0, false},
		{"closingLine", 0, false},
		{"firstLine", 0, true},
		{"lineAbove", 0, true},
		{"lineAbove", 1, false},
		{"wholeDecl", 0, true},
		{"nested", 0, false},
		{"nested", 1, true},
		{"indented", 0, false},
	}
	for _, tt := range tests {
		call := calls[tt.fn][tt.idx]
		if got := info.suppresses(fset, call); got != tt.want {
			t.Errorf("%s call %d: Suppresses = %v, want %v", tt.fn, tt.idx, got, tt.want)
		}
	}

	// An argument on its own line is covered by a directive on that line.
	arg := calls["argLine"][0].Args[0]
	if !info.suppressesAt(fset, arg.Pos()) {
		t.Error("argument on the directive's line should be suppressed")
	}
}

func TestNolintFileSuppressed(t *testing.T) {
	const src = `//nolint:temporalcheck
package p

func f() { g() }
`
	fset, file := parseNolintFile(t, src)
	info := collectNolint(fset, file)

	var call ast.Node
	ast.Inspect(file, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			call = c
		}
		return true
	})

	if !info.suppresses(fset, call) {
		t.Error("a directive before the package clause should suppress the whole file")
	}
}
