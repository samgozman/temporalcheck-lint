package registration

import (
	"fmt"
	"go/types"
	"sort"
)

// helperFact records what a function registers on each of its worker
// parameters, transitively through the helpers it passes them to. Positions
// are kept as text: facts outlive the FileSet of the package that made them.
type helperFact struct {
	Params []paramRegs
}

// paramRegs is what a helper registers on one worker parameter.
type paramRegs struct {
	Index int
	Regs  []factReg
	// Escapes marks a parameter the helper passes somewhere we can't follow,
	// so it may register more than Regs lists.
	Escapes bool
}

// factReg is a registration carried in a fact.
type factReg struct {
	Kind    int
	Names   []string
	Extra   []string
	Execs   []execInfo // what a registered workflow executes
	Opaque  bool
	Dynamic bool
	NoCheck bool
	Display string
	Where   string
}

func (*helperFact) AFact() {}

func (f *helperFact) String() string {
	n := 0
	for _, p := range f.Params {
		n += len(p.Regs)
	}
	return fmt.Sprintf("registers %d target(s) on %d worker parameter(s)", n, len(f.Params))
}

// exportHelperFacts exports a fact for every exported function in this package
// that registers on, or loses track of, one of its worker parameters. Only an
// exported function can be called from another package; callers in this
// package compute the same answer directly.
func (p *pkgState) exportHelperFacts() {
	fns := make([]*types.Func, 0, len(p.funcs))
	for fn := range p.funcs {
		if fn.Exported() {
			fns = append(fns, fn)
		}
	}
	sort.Slice(fns, func(i, j int) bool { return fns[i].Pos() < fns[j].Pos() })
	for _, fn := range fns {
		params := p.paramRegsOf(fn)
		if len(params) == 0 {
			continue
		}
		fact := &helperFact{}
		for _, pr := range params {
			fact.Params = append(fact.Params, *pr)
		}
		sort.Slice(fact.Params, func(i, j int) bool { return fact.Params[i].Index < fact.Params[j].Index })
		p.pass.ExportObjectFact(fn, fact)
	}
}

// paramRegsOf computes what a function declared in this package registers on
// each worker parameter. Recursion through a cycle of helpers contributes
// nothing more on the second visit.
func (p *pkgState) paramRegsOf(fn *types.Func) map[int]*paramRegs {
	if memo, ok := p.paramMemo[fn]; ok {
		return memo
	}
	if p.inProgress[fn] {
		return nil
	}
	p.inProgress[fn] = true
	defer delete(p.inProgress, fn)

	out := map[int]*paramRegs{}
	params := fn.Type().(*types.Signature).Params()
	for i := 0; i < params.Len(); i++ {
		obj := params.At(i)
		if !isRegistry(obj.Type()) {
			continue
		}
		pr := &paramRegs{Index: i, Escapes: p.escapes[obj] || p.reassigned[obj]}
		for _, r := range p.expand(obj) {
			if r.escapes {
				pr.Escapes = true
				continue
			}
			pr.Regs = append(pr.Regs, p.toFact(r))
		}
		if len(pr.Regs) > 0 || pr.Escapes {
			out[i] = pr
		}
	}
	p.paramMemo[fn] = out
	return out
}

// imported returns what a helper registers on its i-th parameter: computed for
// a function of this package, read from its fact otherwise. ok is false when
// the helper's parameter escapes or the helper is unknown.
func (p *pkgState) imported(callee *types.Func, i int) (*paramRegs, bool) {
	if callee == nil {
		return nil, false
	}
	if callee.Pkg() == p.pass.Pkg {
		pr := p.paramRegsOf(callee)[i]
		return pr, pr == nil || !pr.Escapes
	}
	var fact helperFact
	if !p.pass.ImportObjectFact(callee, &fact) {
		return nil, true // no fact: it registers nothing on its parameters
	}
	for k := range fact.Params {
		if fact.Params[k].Index == i {
			pr := &fact.Params[k]
			return pr, !pr.Escapes
		}
	}
	return nil, true
}

func (p *pkgState) toFact(r *reg) factReg {
	where := r.where
	if r.helperWhere != "" {
		where = r.helperWhere
	}
	execs := r.execs
	if r.fn != nil && r.kind == kindWorkflow && p.closure != nil {
		execs = p.execsOf(r.fn)
	}
	return factReg{
		Kind:    int(r.kind),
		Names:   r.names,
		Extra:   r.extra,
		Execs:   execs,
		Opaque:  r.opaque,
		Dynamic: r.dynamic,
		NoCheck: r.noCheck,
		Display: r.display,
		Where:   where,
	}
}

// expand returns every registration on a worker value: the direct Register*
// calls, plus those each helper call makes, placed at the helper call. A
// helper we can't resolve, or one that loses track of its parameter, yields a
// marker registration with escapes set.
func (p *pkgState) expand(obj types.Object) []*reg {
	out := append([]*reg(nil), p.regs[obj]...)
	for _, hc := range p.helperCalls[obj] {
		pr, ok := p.imported(hc.callee, hc.index)
		if !ok {
			out = append(out, &reg{escapes: true, opaque: true, pos: hc.call.Pos(), node: hc.call, blocks: hc.blocks})
		}
		if pr == nil {
			continue
		}
		p.group++
		label := types.ExprString(hc.call.Fun)
		for _, fr := range pr.Regs {
			out = append(out, &reg{
				kind:        kind(fr.Kind),
				names:       fr.Names,
				extra:       fr.Extra,
				execs:       fr.Execs,
				opaque:      fr.Opaque,
				dynamic:     fr.Dynamic,
				noCheck:     fr.NoCheck,
				display:     fr.Display,
				where:       fr.Where,
				helperWhere: fr.Where,
				label:       label,
				pos:         hc.call.Pos(),
				node:        hc.call,
				group:       p.group,
				blocks:      hc.blocks,
			})
		}
	}
	return out
}
