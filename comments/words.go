package comments

import (
	"go/ast"
	"strings"

	"github.com/tsaarni/govibekill"
)

// words reports comments longer than the limit for their place: package
// comment, doc comment of a complex function, comment inside a function, or
// any other comment.
func (c Config) words(p *govibekill.Pass) {
	for _, f := range p.Files {
		limit := map[*ast.CommentGroup]int{}
		if f.Doc != nil {
			limit[f.Doc] = c.PkgDocWords
		}
		for _, fn := range f.Funcs {
			if fn.Decl.Doc != nil && c.complex(f, fn) {
				limit[fn.Decl.Doc] = c.LongDocWords
			}
			for _, cg := range fn.Comments {
				limit[cg] = c.BodyWords
			}
		}
		for _, cg := range f.Comments {
			max, ok := limit[cg]
			if !ok {
				max = c.DocWords
			}
			if n := len(strings.Fields(cg.Text())); n > max {
				p.Report(cg, "comment has %d words, max %d", n, max)
			}
		}
	}
}
