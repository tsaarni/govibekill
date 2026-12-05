package comments

import (
	"go/ast"
	"strings"

	"github.com/tsaarni/govibekill"
)

// density reports functions and files with too many comment lines for their
// code lines.
func (c Config) density(p *govibekill.Pass) {
	for _, f := range p.Files {
		var fileComments, fileCode int
		for _, fn := range f.Funcs {
			code := len(fn.CodeLines)
			comments := 0
			for _, cg := range fn.Comments {
				comments += textLines(cg)
			}
			fileComments += comments
			fileCode += code
			if comments > c.Density.FreeLines && ratio(comments, code) > c.Density.Func {
				p.Report(fn.Decl, "%s has %d comment lines for %d code lines (%.2f), max %.2f: comment only what the code cannot say",
					fn.Decl.Name.Name, comments, code, ratio(comments, code), c.Density.Func)
			}
		}
		if fileCode >= c.Density.FileMinLines && ratio(fileComments, fileCode) > c.Density.File {
			p.Report(f.File, "functions have %d comment lines for %d code lines (%.2f), max %.2f: comment only what the code cannot say",
				fileComments, fileCode, ratio(fileComments, fileCode), c.Density.File)
		}
	}
}

// textLines counts the lines of a comment, without directives such as //go:.
func textLines(cg *ast.CommentGroup) int {
	text := strings.TrimSpace(cg.Text())
	if text == "" {
		return 0
	}
	return strings.Count(text, "\n") + 1
}

func ratio(a, b int) float64 {
	return float64(a) / float64(b)
}
