// Package nolint honors //nolint directives for the temporalcheck plugin's analyzers.
// Each analyzer applies suppression itself so it behaves identically in standalone
// analysistest runs (where golangci-lint filtering doesn't happen).
//
// golangci-lint exposes the whole plugin as "temporalcheck", so a bare //nolint,
// //nolint:all, or //nolint:temporalcheck suppresses any of its analyzers.
package nolint

import (
	"go/ast"
	"go/token"
	"strings"
)

// pluginName is the name a //nolint list must use to suppress this plugin.
const pluginName = "temporalcheck"

// directive reports whether text is a //nolint directive that suppresses this plugin.
func directive(text string) bool {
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

// Info records where suppressing directives appear in a file.
// The zero value suppresses nothing; obtain a populated value from Collect.
type Info struct {
	fileSuppressed bool       // a directive before the package clause suppresses the whole file
	spans          []lineSpan // line ranges a directive covers
}

// lineSpan is an inclusive range of lines.
type lineSpan struct{ from, to int }

// Collect scans the file's comments for suppressing directives and works out
// the lines each one covers, the way golangci-lint does: a directive covers
// its own line, and a directive on the line above a node that starts in the
// same column (a statement or declaration under its own //nolint line) covers
// that whole node. A directive on an argument line or after a closing paren
// covers that line only, not the call around it. Matching golangci-lint
// matters because the analyzers suppress before golangci-lint sees anything:
// a broader rule here would hide diagnostics golangci-lint would have kept.
func Collect(fset *token.FileSet, file *ast.File) Info {
	info := Info{}
	type directivePos struct{ line, col int }
	var directives []directivePos
	for _, group := range file.Comments {
		for _, c := range group.List {
			if !directive(c.Text) {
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

// Suppresses reports whether a directive covers a diagnostic reported at the
// start of node.
func (info Info) Suppresses(fset *token.FileSet, node ast.Node) bool {
	return info.SuppressesAt(fset, node.Pos())
}

// SuppressesAt reports whether a directive covers a diagnostic reported at
// pos: the whole file is suppressed, or pos is on a line a directive covers.
func (info Info) SuppressesAt(fset *token.FileSet, pos token.Pos) bool {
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
