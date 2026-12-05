package comments

import (
	"go/ast"
	"strings"

	"github.com/tsaarni/govibekill"
)

// length reports comments with more words than the limit for their place:
// package comment, doc comment of a complex function, comment inside a
// function, or any other comment.
func (c Config) length(p *govibekill.Pass) {
	for _, f := range p.Files {
		limit := map[*ast.CommentGroup]int{}
		if f.Doc != nil {
			limit[f.Doc] = c.Length.PackageDoc
		}
		for _, fn := range f.Funcs {
			if fn.Decl.Doc != nil && c.complex(f, fn) {
				limit[fn.Decl.Doc] = c.Length.ComplexDoc
			}
			for _, cg := range fn.Comments {
				limit[cg] = c.Length.Body
			}
		}
		for _, cg := range f.Comments {
			max, ok := limit[cg]
			if !ok {
				max = c.Length.Doc
			}
			if n := len(strings.Fields(cg.Text())); n > max {
				p.Report(cg, "comment has %d words, max %d", n, max)
			}
		}
	}
}
