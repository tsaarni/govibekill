package patterns

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"

	"github.com/tsaarni/govibekill"
)

// logAndReturn reports `if err != nil` blocks that log the error and return
// it, so it gets logged again further up.
func logAndReturn(p *govibekill.Pass) {
	for _, f := range code(p) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			ifs, ok := n.(*ast.IfStmt)
			if !ok || !isErrCheck(ifs.Cond) {
				return true
			}
			logged, returned := false, false
			for _, s := range ifs.Body.List {
				switch s := s.(type) {
				case *ast.ExprStmt:
					if call, ok := s.X.(*ast.CallExpr); ok {
						if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
							if x, ok := sel.X.(*ast.Ident); ok && isLogger(x.Name) {
								logged = true
							}
						}
					}
				case *ast.ReturnStmt:
					returned = returned || mentionsErr(s)
				}
			}
			if logged && returned {
				p.Report(ifs, "error is both logged and returned")
			}
			return true
		})
	}
}

// isLogger reports whether name looks like a logging package or logger, such
// as log, slog, logger or reqLog, but not catalog.
func isLogger(name string) bool {
	switch strings.ToLower(name) {
	case "log", "slog", "klog", "glog", "logr", "logrus", "zap", "zerolog", "logger":
		return true
	}
	return strings.HasSuffix(name, "Log") || strings.HasSuffix(name, "Logger")
}

// failedTo reports error messages that start with "failed to", which repeats
// itself when errors are wrapped.
func failedTo(p *govibekill.Pass) {
	for _, f := range code(p) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Errorf" && sel.Sel.Name != "New" {
				return true
			}
			if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if s, err := strconv.Unquote(lit.Value); err == nil && strings.HasPrefix(s, "failed to") {
					p.Report(call, "error message starts with \"failed to\"")
				}
			}
			return true
		})
	}
}

func blankErr(p *govibekill.Pass) {
	for _, f := range p.Files {
		ast.Inspect(f.File, func(n ast.Node) bool {
			a, ok := n.(*ast.AssignStmt)
			if !ok || len(a.Lhs) != 1 || len(a.Rhs) != 1 {
				return true
			}
			lhs, ok1 := a.Lhs[0].(*ast.Ident)
			rhs, ok2 := a.Rhs[0].(*ast.Ident)
			if ok1 && ok2 && lhs.Name == "_" && rhs.Name == "err" {
				p.Report(a, "error is discarded with _ = err")
			}
			return true
		})
	}
}

func isErrCheck(cond ast.Expr) bool {
	b, ok := cond.(*ast.BinaryExpr)
	if !ok || b.Op != token.NEQ {
		return false
	}
	id, ok := b.X.(*ast.Ident)
	return ok && id.Name == "err"
}

func mentionsErr(r *ast.ReturnStmt) bool {
	found := false
	for _, res := range r.Results {
		ast.Inspect(res, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "err" {
				found = true
			}
			return !found
		})
	}
	return found
}
