package heartbeat

import (
	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/temporalsdk"
	"go/types"
	"testing"
)

// TestFactStrings: each fact renders as the text fixtures expect, and AFact
// marks it as a fact type.
func TestFactStrings(t *testing.T) {
	tests := []struct {
		fact interface {
			AFact()
			String() string
		}
		want string
	}{
		{&heartbeatFact{}, "heartbeats"},
		{&heartbeatFact{Unknown: true}, "may heartbeat"},
		{&reachFact{}, "reaches the Temporal SDK"},
	}
	for _, tt := range tests {
		tt.fact.AFact()
		if got := tt.fact.String(); got != tt.want {
			t.Errorf("String() = %q, want %q", got, tt.want)
		}
	}
}

// TestInSDK: the module root and its packages are the SDK; a module that only
// shares the prefix is not.
func TestInSDK(t *testing.T) {
	for path, want := range map[string]bool{
		"go.temporal.io/sdk":          true,
		"go.temporal.io/sdk/activity": true,
		"go.temporal.io/sdkextra":     false,
		"payments":                    false,
	} {
		if got := inSDK(path); got != want {
			t.Errorf("inSDK(%q) = %v, want %v", path, got, want)
		}
	}
}

// TestAsyncVerdict: activity.ErrResultPending and an SDK TaskToken field mark
// asynchronous completion; same-named objects outside the SDK, or other SDK
// variables, don't. (The shared stub has neither symbol, so no fixture pins it.)
func TestAsyncVerdict(t *testing.T) {
	act := types.NewPackage(temporalsdk.ActivityPkg, "activity")
	internalPkg := types.NewPackage("go.temporal.io/sdk/internal", "internal")
	paymentsPkg := types.NewPackage("payments", "payments")
	bytes := types.NewSlice(types.Typ[types.Byte])
	errType := types.Universe.Lookup("error").Type()
	tests := []struct {
		v    *types.Var
		want verdict
	}{
		{types.NewVar(0, act, "ErrResultPending", errType), unknown},
		{types.NewField(0, internalPkg, "TaskToken", bytes, false), unknown},
		{types.NewVar(0, act, "ErrOther", errType), never},
		{types.NewVar(0, internalPkg, "ErrResultPending", errType), never},
		{types.NewVar(0, internalPkg, "TaskToken", bytes), never},
		{types.NewField(0, paymentsPkg, "TaskToken", bytes, false), never},
		{types.NewVar(0, paymentsPkg, "ErrResultPending", errType), never},
		{types.NewVar(0, nil, "TaskToken", bytes), never},
	}
	for _, tt := range tests {
		if got := asyncVerdict(tt.v); got != tt.want {
			t.Errorf("asyncVerdict(%s %s) = %d, want %d", tt.v.Pkg(), tt.v.Name(), got, tt.want)
		}
	}
}
