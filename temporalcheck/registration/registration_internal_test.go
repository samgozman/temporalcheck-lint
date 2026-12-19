package registration

import (
	"go/token"
	"go/types"
	"testing"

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
