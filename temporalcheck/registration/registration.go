// Package registration checks Temporal worker registrations. Registering the
// same activity or workflow name twice on one worker makes the SDK panic at
// startup, so that baseline is always on. Opt-in, it also checks that every
// activity and child workflow a registered workflow executes is registered on
// the same worker, which otherwise fails every run.
package registration

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"

	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/nolint"
	"golang.org/x/tools/go/analysis"
)

// Settings configures the registration analyzer.
type Settings struct {
	Disabled        bool
	RequireComplete bool // also flag executions the worker never registers
}

// Tags suffix each diagnostic so it is clear which check produced it.
const (
	tagDuplicate = "duplicate"
	tagComplete  = "require-complete"
)

// NewAnalyzer builds the registration analyzer for the given settings.
func NewAnalyzer(settings Settings) *analysis.Analyzer {
	c := &checker{disabled: settings.Disabled, requireComplete: settings.RequireComplete}
	return &analysis.Analyzer{
		Name: "registration",
		Doc:  "flag a Temporal activity or workflow registered twice on the same worker, which panics at startup, and (opt-in) a registered workflow that executes an activity or child workflow its worker never registers",
		URL:  "https://github.com/samgozman/temporalcheck-lint",
		Run:  c.run,
		// A helper that takes a worker and registers on it exports what it
		// registers, so a duplicate split between the helper and its caller, or
		// across packages, is still seen. A function exports what it executes,
		// so a worker in one package is checked against workflows in another.
		FactTypes: []analysis.Fact{new(helperFact), new(execFact), new(queueFact)},
	}
}

// checker threads the analyzer settings through the walk.
type checker struct {
	disabled        bool
	requireComplete bool
}

func (c *checker) run(pass *analysis.Pass) (any, error) {
	if c.disabled {
		return nil, nil
	}
	p := collect(pass)
	if c.requireComplete {
		p.computeExecs()
	}
	p.exportHelperFacts()
	for _, obj := range p.order {
		if p.reassigned[obj] {
			continue // one variable, several workers: we can't tell which is which
		}
		p.checkDuplicates(obj)
		if c.requireComplete && p.owned[obj] && !p.escapes[obj] {
			p.checkComplete(obj)
		}
	}
	return nil, nil
}

// pkgState holds everything collected from one package.
type pkgState struct {
	pass *analysis.Pass
	// regs maps each worker value to the registrations made on it directly in
	// this package, in source order.
	regs map[types.Object][]*reg
	// helperCalls maps each worker value to the calls that pass it to a helper.
	helperCalls map[types.Object][]*helperCall
	// escapes marks worker values that flow somewhere we can't follow (aliased,
	// stored, or passed to a function we can't resolve).
	escapes map[types.Object]bool
	// assigns counts the value assignments to each worker variable.
	assigns    map[types.Object]int
	reassigned map[types.Object]bool
	// order lists the worker values in first-seen order so reports are stable.
	order []types.Object
	seen  map[types.Object]bool
	// nolint holds each file's directives, keyed by the file's start position.
	nolint map[*token.File]nolint.Info
	// paramMemo caches what a function in this package registers on each of its
	// worker parameters; inProgress breaks recursion.
	paramMemo  map[*types.Func]map[int]*paramRegs
	inProgress map[*types.Func]bool
	// funcs maps each function declared in this package to its declaration.
	funcs map[*types.Func]*ast.FuncDecl
	group int
	// owned marks worker variables created by worker.New, the ones whose full
	// set of registrations is in view for the completeness check.
	owned map[types.Object]bool
	// closure holds what each function in this package executes (set only when
	// the completeness check is on); queues says which option kinds may carry a
	// TaskQueue in this package or its dependencies.
	closure map[*types.Func]map[execInfo]bool
	queues  queueFact
}

// helperCall is a call that passes a worker value to a function that may
// register on it.
type helperCall struct {
	call   *ast.CallExpr
	callee *types.Func // nil when the callee can't be resolved statically
	index  int
	blocks []ast.Node
}

func (p *pkgState) note(obj types.Object) {
	if !p.seen[obj] {
		p.seen[obj] = true
		p.order = append(p.order, obj)
	}
}

// checkDuplicates reports every registration whose name an earlier registration
// on the same worker already took, when the earlier one always runs first: it
// sits in the same block or an enclosing one. Registrations in sibling branches
// (if/else, switch cases) are never compared. The registrations one helper call
// expands into are reported together, once, at that call.
func (p *pkgState) checkDuplicates(obj types.Object) {
	all := p.expand(obj)
	sort.SliceStable(all, func(i, j int) bool { return all[i].pos < all[j].pos })

	type finding struct {
		at, first *reg
		name      string
		more      int
	}
	var (
		findings []*finding
		byNode   = map[ast.Node]*finding{}
		seen     = map[kind]map[string][]*reg{kindActivity: {}, kindWorkflow: {}}
	)
	for _, r := range all {
		if !r.opaque && !r.noCheck {
			if first, name, more := p.conflict(r, seen[r.kind]); first != nil {
				if f := byNode[r.node]; f != nil {
					f.more += 1 + more
				} else {
					f = &finding{at: r, first: first, name: name, more: more}
					byNode[r.node] = f
					findings = append(findings, f)
				}
			}
		}
		for _, n := range r.names {
			seen[r.kind][n] = append(seen[r.kind][n], r)
		}
	}
	for _, f := range findings {
		p.reportDuplicate(obj, f.at, f.first, f.name, f.more)
	}
}

// conflict returns the earlier registration r collides with, the colliding
// name, and how many more of r's names also collide.
func (p *pkgState) conflict(r *reg, seen map[string][]*reg) (*reg, string, int) {
	var (
		first *reg
		name  string
		more  int
	)
	for _, n := range r.names {
		for _, e := range seen[n] {
			if e.group != 0 && e.group == r.group {
				continue // both expanded from one helper call: reported in the helper
			}
			if !encloses(e.blocks, r.blocks) {
				continue
			}
			if first == nil {
				first, name = e, n
			} else {
				more++
			}
			break
		}
	}
	return first, name, more
}

// encloses reports whether the innermost block of the earlier registration is
// the same as, or an ancestor of, the innermost block of the later one.
func encloses(earlier, later []ast.Node) bool {
	if len(earlier) == 0 {
		return false
	}
	inner := earlier[len(earlier)-1]
	for _, b := range later {
		if b == inner {
			return true
		}
	}
	return false
}

func (p *pkgState) reportDuplicate(obj types.Object, r, first *reg, name string, more int) {
	if p.suppressed(r.node) {
		return
	}
	extra := ""
	if more > 0 {
		extra = pluralMore(more)
	}
	// The message names the first registration rather than attaching it as
	// related information: golangci-lint reports each related entry as an
	// issue of its own, which would double the count.
	p.pass.Report(analysis.Diagnostic{
		Pos: r.node.Pos(),
		Message: r.label + ": " + r.kind.noun() + " " + quote(name) + r.origin() +
			" is already registered on worker " + quote(obj.Name()) + " by " + first.display +
			" at " + first.where + extra + "; the SDK panics at startup (" + tagDuplicate + ")",
	})
}

func (p *pkgState) suppressed(node ast.Node) bool {
	f := p.pass.Fset.File(node.Pos())
	return p.nolint[f].Suppresses(p.pass.Fset, node)
}
