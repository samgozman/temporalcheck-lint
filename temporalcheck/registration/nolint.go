// This file reads //nolint directives for one purpose only: to shape the
// require-complete suggested fix (see reportMissing). No analyzer drops a
// diagnostic itself; golangci-lint's nolint processor filters every
// temporalcheck diagnostic, which keeps nolintlint's unused-directive check
// accurate. golangci-lint knows the whole plugin as "temporalcheck", so a
// bare //nolint, //nolint:all or //nolint:temporalcheck covers any analyzer.

package registration

import (
	"go/ast"
	"go/token"
	"strings"
)

// pluginName is the name a //nolint list must use to suppress this plugin.
const pluginName = "temporalcheck"

// nolintDirective reports whether text is a //nolint directive that suppresses this plugin.
func nolintDirective(text string) bool {
	if !strings.HasPrefix(text, "//nolint") {
		return false
	}

	rest := strings.TrimPrefix(text, "//nolint")
	if rest == "" {
		return true // bare //nolint suppresses every linter
	}

	if !strings.HasPrefix(rest, ":") {
		return false // e.g. "//nolintfoo"
	}

	list := strings.TrimPrefix(rest, ":")
	if i := strings.Index(list, "//"); i >= 0 {
		list = list[:i]
	}

	for _, name := range strings.Split(list, ",") {
		switch strings.TrimSpace(name) {
		case "all", pluginName:
			return true
		}
	}

	return false
}

// nolintInfo records where suppressing directives appear in a file.
// The zero value suppresses nothing; obtain a populated value from collectNolint.
type nolintInfo struct {
	fileSuppressed bool       // a directive before the package clause suppresses the whole file
	spans          []lineSpan // line ranges a directive covers
}

// lineSpan is an inclusive range of lines.
type lineSpan struct{ from, to int }

// collectNolint scans the file's comments for suppressing directives and works out
// the lines each one covers, the way golangci-lint does: a directive covers
// its own line, and a directive on the line above a node that starts in the
// same column (a statement or declaration under its own //nolint line) covers
// that whole node. A directive on an argument line or after a closing paren
// covers that line only, not the call around it. Matching golangci-lint
// matters because the fix is built for the diagnostics it will keep.
func collectNolint(fset *token.FileSet, file *ast.File) nolintInfo {
	info := nolintInfo{}
	type directivePos struct{ line, col int }
	var directives []directivePos
	for _, group := range file.Comments {
		for _, c := range group.List {
			if !nolintDirective(c.Text) {
				continue
			}
			pos := fset.Position(c.Pos())
			directives = append(directives, directivePos{pos.Line, pos.Column})
			info.spans = append(info.spans, lineSpan{pos.Line, pos.Line})
			if c.Pos() < file.Package {
				info.fileSuppressed = true
			}
		}
	}
	if len(directives) == 0 || info.fileSuppressed {
		return info
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		start := fset.Position(n.Pos())
		for _, d := range directives {
			if d.line == start.Line-1 && d.col == start.Column {
				info.spans = append(info.spans, lineSpan{d.line, fset.Position(n.End()).Line})
			}
		}
		return true
	})
	return info
}

// suppresses reports whether a directive covers a diagnostic reported at the
// start of node.
func (info nolintInfo) suppresses(fset *token.FileSet, node ast.Node) bool {
	return info.suppressesAt(fset, node.Pos())
}

// suppressesAt reports whether a directive covers a diagnostic reported at
// pos: the whole file is suppressed, or pos is on a line a directive covers.
func (info nolintInfo) suppressesAt(fset *token.FileSet, pos token.Pos) bool {
	if info.fileSuppressed {
		return true
	}
	line := fset.Position(pos).Line
	for _, s := range info.spans {
		if s.from <= line && line <= s.to {
			return true
		}
	}
	return false
}
