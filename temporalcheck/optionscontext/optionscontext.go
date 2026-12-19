// Package optionscontext flags a workflow.Execute{Activity,LocalActivity,ChildWorkflow}
// call whose context carries a conflicting With*Options helper applied in the same
// function. It fires only on seen contradictions, never on absence, so it stays
// near-zero-false-positive. The flow analysis (internal/ctxflow) is
// intra-procedural: it bails to "unknown" on a bare parameter, opaque
// reassignment, closure capture, or branch-dependent value.
package optionscontext

import (
	"go/ast"

	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/ctxflow"
	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/nolint"
	"golang.org/x/tools/go/analysis"
)

const (
	// tagOptionsContext suffixes the diagnostic so it is clear which check
	// produced it.
	tagOptionsContext = "options-context"
)

// Settings configures the optionscontext analyzer.
type Settings struct {
	Disabled bool
}

// NewAnalyzer builds the optionscontext analyzer for the given settings.
func NewAnalyzer(settings Settings) *analysis.Analyzer {
	c := &checker{disabled: settings.Disabled}
	return &analysis.Analyzer{
		Name: "optionscontext",
		Doc:  "flag a Temporal workflow.Execute{Activity,LocalActivity,ChildWorkflow} call whose context carries a conflicting With*Options helper applied in the same function, so the options it reads never apply",
		URL:  "https://github.com/samgozman/temporalcheck-lint",
		Run:  c.run,
	}
}

// checker threads the analyzer settings through the AST walk.
type checker struct {
	disabled bool
}

func (c *checker) run(pass *analysis.Pass) (any, error) {
	if c.disabled {
		return nil, nil
	}
	for _, file := range pass.Files {
		nolint := nolint.Collect(pass.Fset, file)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ctxflow.Walk(pass, fn.Body, func(ex ctxflow.Exec) {
				checkConflict(pass, nolint, ex)
			})
		}
	}
	return nil, nil
}
