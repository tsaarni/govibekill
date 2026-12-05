package patterns

import (
	"go/ast"
	"strings"

	"github.com/tsaarni/govibekill"
)

// nolint reports directives that silence a linter. CommentGroup.Text drops
// directives, so the raw text is used. Prose has a space after //.
func nolint(p *govibekill.Pass) {
	for _, f := range p.Files {
		for _, cg := range f.Comments {
			for _, c := range cg.List {
				if strings.HasPrefix(c.Text, "//nolint") || strings.HasPrefix(c.Text, "//lint:ignore") {
					p.Report(c, "linter is silenced: %s", c.Text)
				}
			}
		}
	}
}

func skipTest(p *govibekill.Pass) {
	for _, f := range p.Files {
		if !f.Test {
			continue
		}
		ast.Inspect(f.File, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
					switch sel.Sel.Name {
					case "Skip", "Skipf", "SkipNow":
						p.Report(call, "test is skipped")
					}
				}
			}
			return true
		})
	}
}

func recoverCall(p *govibekill.Pass) {
	for _, f := range p.Files {
		ast.Inspect(f.File, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok && len(call.Args) == 0 {
				if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "recover" {
					p.Report(call, "panic is recovered")
				}
			}
			return true
		})
	}
}
