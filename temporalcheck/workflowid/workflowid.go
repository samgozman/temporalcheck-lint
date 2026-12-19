// Package workflowid flags a workflow ID built from a random or time-based
// source. Temporal deduplicates starts by workflow ID, so an ID that differs on
// every attempt lets a retried start of the same logical work run it twice.
package workflowid

import (
	"go/ast"
	"go/types"
	"maps"
	"regexp"
	"strings"

	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/nolint"
	"github.com/samgozman/temporalcheck-lint/temporalcheck/internal/temporalsdk"
	"golang.org/x/tools/go/analysis"
)

// Settings configures the workflowid analyzer.
type Settings struct {
	Enabled bool // master switch (default false)
	// AllowIn lists regexps matched against the enclosing function's name
	// ("Func", or "Type.Method" for a method); the rule is silent inside a
	// match. It is for fan-outs that want a fresh ID per run on purpose.
	AllowIn []string
}

// tag suffixes each diagnostic so it is clear which check produced it.
const tag = "workflow-id"

// NewAnalyzer builds the workflowid analyzer for the given settings. An
// invalid AllowIn regexp surfaces as an analysis error from Run rather than
// silently disabling the check.
func NewAnalyzer(settings Settings) *analysis.Analyzer {
	c := &checker{enabled: settings.Enabled}
	for _, p := range settings.AllowIn {
		re, err := regexp.Compile(p)
		if err != nil {
			c.compileErr = err
			break
		}
		c.allowIn = append(c.allowIn, re)
	}
	return &analysis.Analyzer{
		Name: "workflowid",
		Doc:  "flag a client.StartWorkflowOptions ID or workflow.ChildWorkflowOptions WorkflowID built from a random or time-based uuid, time.Now, or (for a start ID) workflow.Now, which defeats Temporal's deduplication of retried starts or fails a child's replay",
		URL:  "https://github.com/samgozman/temporalcheck-lint",
		Run:  c.run,
	}
}

// checker threads the analyzer settings through the walk.
type checker struct {
	enabled    bool
	allowIn    []*regexp.Regexp
	compileErr error
}

func (c *checker) run(pass *analysis.Pass) (any, error) {
	if c.compileErr != nil {
		return nil, c.compileErr
	}
	if !c.enabled {
		return nil, nil
	}
	for _, file := range pass.Files {
		// Tests start workflows against a test server and want a fresh ID per
		// run, so a random ID there is intended.
		if strings.HasSuffix(pass.Fset.Position(file.Pos()).Filename, "_test.go") {
			continue
		}
		nl := nolint.Collect(pass.Fset, file)
		for _, decl := range file.Decls {
			fd, isFunc := decl.(*ast.FuncDecl)
			if isFunc && c.allowed(funcName(fd)) {
				continue
			}
			s := &scope{pass: pass, nolint: nl, locals: declLocals(pass, decl)}
			ast.Inspect(decl, s.visit)
		}
	}
	return nil, nil
}

func (c *checker) allowed(name string) bool {
	for _, re := range c.allowIn {
		if re.MatchString(name) {
			return true
		}
	}
	return false
}

// funcName renders a declaration's name as AllowIn matches it: "Func" for a
// function, "Type.Method" for a method (pointer and type parameters dropped).
func funcName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	t := fd.Recv.List[0].Type
	for {
		switch x := t.(type) {
		case *ast.StarExpr:
			t = x.X
			continue
		case *ast.IndexExpr:
			t = x.X
			continue
		case *ast.IndexListExpr:
			t = x.X
			continue
		case *ast.Ident:
			return x.Name + "." + fd.Name.Name
		}
		return fd.Name.Name
	}
}

// declLocals collects singleAssigned for every outermost function body in
// decl: the FuncDecl's, or each function literal of a package-level var.
func declLocals(pass *analysis.Pass, decl ast.Decl) map[types.Object]ast.Expr {
	out := map[types.Object]ast.Expr{}
	ast.Inspect(decl, func(n ast.Node) bool {
		var body *ast.BlockStmt
		switch f := n.(type) {
		case *ast.FuncDecl:
			body = f.Body
		case *ast.FuncLit:
			body = f.Body
		default:
			return true
		}
		if body != nil {
			maps.Copy(out, singleAssigned(pass, body))
		}
		return false
	})
	return out
}

// scope is one top-level declaration being walked.
type scope struct {
	pass   *analysis.Pass
	nolint nolint.Info
	// locals maps each variable of the enclosing function that is assigned
	// exactly once to the expression it is assigned.
	locals map[types.Object]ast.Expr
}

func (s *scope) visit(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.CompositeLit:
		field, ok := idField(s.pass.TypesInfo.TypeOf(n))
		if !ok {
			return true
		}
		for _, elt := range n.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			if key, ok := kv.Key.(*ast.Ident); ok && key.Name == field.name {
				s.check(field, kv.Value)
			}
		}
	case *ast.AssignStmt:
		if len(n.Lhs) != len(n.Rhs) {
			return true
		}
		for i, lhs := range n.Lhs {
			if field, ok := s.assignedField(lhs); ok {
				s.check(field, n.Rhs[i])
			}
		}
	}
	return true
}

// assignedField reports whether lhs is the ID field of an options value
// (opts.ID, cwo.WorkflowID).
func (s *scope) assignedField(lhs ast.Expr) (idFieldInfo, bool) {
	sel, ok := lhs.(*ast.SelectorExpr)
	if !ok {
		return idFieldInfo{}, false
	}
	// A package-qualified variable has no selection; a field always does.
	selection, ok := s.pass.TypesInfo.Selections[sel]
	if !ok {
		return idFieldInfo{}, false
	}
	// A promoted field (o.ID through an embedded StartWorkflowOptions) belongs
	// to the embedded struct, reached by walking the selection's index path.
	owner := selection.Recv()
	path := selection.Index()
	for _, i := range path[:len(path)-1] {
		owner = temporalsdk.Deref(owner).Underlying().(*types.Struct).Field(i).Type()
	}
	field, ok := idField(owner)
	if !ok || sel.Sel.Name != field.name {
		return idFieldInfo{}, false
	}
	return field, true
}

func (s *scope) check(field idFieldInfo, value ast.Expr) {
	t := &trace{scope: s, field: field, seen: map[types.Object]bool{}}
	src, via := t.source(value)
	if src == "" || s.nolint.Suppresses(s.pass.Fset, value) {
		return
	}
	through := ""
	if via != "" {
		through = " (through " + via + ")"
	}
	s.pass.Report(analysis.Diagnostic{
		Pos: value.Pos(),
		End: value.End(),
		Message: field.display + " is built from " + src + through + ", so " + field.consequence +
			"; derive the ID from " + field.derive + " (" + tag + ")",
	})
}
