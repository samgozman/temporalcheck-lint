package optionscontext

import (
	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/ctxflow"
	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/nolint"
	"golang.org/x/tools/go/analysis"
)

// kind is ctxflow's execution flavor, with the names this analyzer's
// diagnostic spells out.
type kind ctxflow.Kind

const (
	kindActivity      = kind(ctxflow.Activity)
	kindLocalActivity = kind(ctxflow.LocalActivity)
	kindChild         = kind(ctxflow.Child)
)

// kindSet is a set of kinds applied to a context, one bit per kind.
type kindSet ctxflow.KindSet

func (k kind) bit() kindSet { return kindSet(ctxflow.Kind(k).Bit()) }

// has reports whether the set contains k.
func (s kindSet) has(k kind) bool { return ctxflow.KindSet(s).Has(ctxflow.Kind(k)) }

// helper is the With*Options function name that applies this kind, used in the
// diagnostic both to name the conflict and to spell out the fix.
func (k kind) helper() string {
	switch k {
	case kindActivity:
		return "WithActivityOptions"
	case kindLocalActivity:
		return "WithLocalActivityOptions"
	default: // kindChild
		return "WithChildOptions"
	}
}

// noun describes the options this kind reads, for the diagnostic's "the X options
// never apply" clause.
func (k kind) noun() string {
	switch k {
	case kindActivity:
		return "activity"
	case kindLocalActivity:
		return "local activity"
	default: // kindChild
		return "child workflow"
	}
}

// assignTargets is kept under its old name for this package's unit test; the
// walker that uses it now lives in ctxflow.
var assignTargets = ctxflow.AssignTargets

// checkConflict fires when the context passed to an Execute* call carries a
// conflicting options kind with no matching one in sight. It is deliberately
// silent on absence: an untracked or empty context (a bare parameter, an opaque
// reassignment) is left alone, and so is a context derived inline in the call.
func checkConflict(pass *analysis.Pass, nl nolint.Info, ex ctxflow.Exec) {
	if !ex.Known || ex.Inline {
		return
	}
	needed := kind(ex.Kind)
	if kindSet(ex.Ctx.Set).has(needed) {
		return // the correct helper appears in the visible chain
	}

	// Honor //nolint ourselves so suppression works the same way in
	// standalone/analysistest runs, not only under golangci-lint. Checked after
	// confirming a real conflict, so unrelated calls cost nothing.
	if nl.SuppressesAt(pass.Fset, ex.Call.Lparen) {
		return
	}

	// Seen contradiction: the context carries a conflicting helper and the matching
	// one was never applied. Last is necessarily a conflicting kind (needed is not
	// in the set), so it names the culprit precisely.
	conflict := kind(ex.Ctx.Last)
	pass.Reportf(ex.Call.Lparen,
		"%s: this ctx is configured with %s, not %s, so the %s options never apply; derive it with ctx = workflow.%s(ctx, opts) (%s)",
		ex.Func.Name(), conflict.helper(), needed.helper(), needed.noun(), needed.helper(), tagOptionsContext)
}
