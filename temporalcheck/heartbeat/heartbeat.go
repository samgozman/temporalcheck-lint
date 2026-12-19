// Package heartbeat flags a workflow.ExecuteActivity call whose activity
// options set a HeartbeatTimeout when the activity it runs never calls
// activity.RecordHeartbeat, directly or through what it calls. Without
// heartbeats the timeout either never fires usefully or kills a healthy long
// run. The options are read with the intra-procedural context flow of
// internal/ctxflow; the activity's body is followed through its own package
// and, through facts, into the packages it calls.
package heartbeat

import (
	"go/ast"

	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/ctxflow"
	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/nolint"
	"golang.org/x/tools/go/analysis"
)

// tagHeartbeat suffixes the diagnostic so it is clear which check produced it.
const tagHeartbeat = "heartbeat"

// Settings configures the heartbeat analyzer. It is opt-in: a worker
// interceptor that heartbeats for every activity is invisible here.
type Settings struct {
	Enabled bool
}

// NewAnalyzer builds the heartbeat analyzer for the given settings.
func NewAnalyzer(settings Settings) *analysis.Analyzer {
	c := &checker{enabled: settings.Enabled}
	return &analysis.Analyzer{
		Name: "heartbeat",
		Doc:  "flag a Temporal workflow.ExecuteActivity call whose options set a HeartbeatTimeout while the activity never calls activity.RecordHeartbeat, so the timeout can't work as intended",
		URL:  "https://github.com/samgozman/temporalcheck-lint",
		Run:  c.run,
		// An exported function exports whether it heartbeats (or may, through a
		// call we can't follow), so an activity calling into another package, or
		// declared in one, is judged on what that package does. A package fact
		// marks the packages that can see the SDK at all.
		FactTypes: []analysis.Fact{new(heartbeatFact), new(reachFact)},
	}
}

// checker threads the analyzer settings through the walk.
type checker struct {
	enabled bool
}

func (c *checker) run(pass *analysis.Pass) (any, error) {
	if !c.enabled || inSDK(pass.Pkg.Path()) {
		return nil, nil
	}
	p := newPkgState(pass)
	p.exportFacts()
	if !p.reach {
		return nil, nil // without the SDK there is no ExecuteActivity to check
	}
	for _, file := range pass.Files {
		nl := nolint.Collect(pass.Fset, file)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ctxflow.Walk(pass, fn.Body, func(ex ctxflow.Exec) {
				p.check(nl, fn, ex)
			})
		}
	}
	return nil, nil
}
