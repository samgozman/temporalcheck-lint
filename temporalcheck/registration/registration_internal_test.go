package registration

import (
	"go/token"
	"go/types"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/temporalsdk"
)

// TestRegisterMethod: a Register* name in the worker package that isn't a
// method of the registry interfaces (here, a plain function) is not matched.
func TestRegisterMethod(t *testing.T) {
	pkg := types.NewPackage(temporalsdk.WorkerPkg, "worker")
	fn := types.NewFunc(token.NoPos, pkg, "RegisterActivity", types.NewSignatureType(nil, nil, nil, nil, nil, false))
	if _, ok := registerMethod(fn); ok {
		t.Fatal("plain function matched as a registry method")
	}
}

// TestHelperFactString: the fact renders as a short summary, and AFact marks
// it as a fact type.
func TestHelperFactString(t *testing.T) {
	f := &helperFact{Params: []paramRegs{{Index: 0, Regs: []factReg{{}, {}}}}}
	f.AFact()
	if got, want := f.String(), "registers 2 target(s) on 1 worker parameter(s)"; got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}
}

func TestPluralMore(t *testing.T) {
	if got := pluralMore(1); got != " (and 1 more name)" {
		t.Fatalf("pluralMore(1) = %q", got)
	}
	if got := pluralMore(3); got != " (and 3 more names)" {
		t.Fatalf("pluralMore(3) = %q", got)
	}
}

// TestFactMarkers: the fact types mark themselves and render a summary.
func TestFactMarkers(t *testing.T) {
	e := &execFact{Execs: []execInfo{{}}}
	e.AFact()
	if got := e.String(); got != "executes 1 target(s)" {
		t.Fatalf("execFact.String() = %q", got)
	}
	q := &queueFact{Activity: true}
	q.AFact()
	if got := q.String(); got != "sets TaskQueue (activity true, child false)" {
		t.Fatalf("queueFact.String() = %q", got)
	}
}

// TestLineEnd: an insertion goes at the end of the statement's line, or at the
// end of the file when the statement sits on the last line.
func TestLineEnd(t *testing.T) {
	fset := token.NewFileSet()
	f := fset.AddFile("x.go", -1, 10)
	f.SetLines([]int{0, 4}) // "abc\nefghi" -- two lines
	p := &pkgState{pass: &analysis.Pass{Fset: fset}}
	if got, want := p.lineEnd(f.Pos(1)), f.Pos(3); got != want {
		t.Fatalf("lineEnd(line 1) = %d, want %d", got, want)
	}
	if got, want := p.lineEnd(f.Pos(6)), token.Pos(f.Base()+f.Size()); got != want {
		t.Fatalf("lineEnd(last line) = %d, want %d", got, want)
	}
}
