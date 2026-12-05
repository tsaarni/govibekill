package comments

import (
	"go/ast"
	"strings"

	"github.com/tsaarni/govibekill"
)

// Methods that implement well-known interfaces. Their doc comment is optional,
// since a required one tends to repeat the interface.
var interfaceMethods = map[string]bool{
	"Close": true, "Error": true, "Format": true, "GoString": true, "Len": true, "Less": true,
	"MarshalJSON": true, "MarshalText": true, "MarshalYAML": true, "Read": true, "ServeHTTP": true,
	"String": true, "Swap": true, "UnmarshalJSON": true, "UnmarshalText": true, "UnmarshalYAML": true,
	"Unwrap": true, "Write": true,
}

// doc reports missing doc comments on exported and complex declarations, and
// doc comments that do not start with the name.
func (c Config) doc(p *govibekill.Pass) {
	for _, f := range p.Files {
		for _, fn := range f.Funcs {
			name := fn.Decl.Name.Name
			switch {
			case hasText(fn.Decl.Doc):
				if ast.IsExported(name) {
					docName(p, fn.Decl.Doc, name)
				}
			case c.complex(f, fn):
				p.Report(fn.Decl.Type, "%s has complexity %d and %d lines: add a doc comment that explains what is not obvious", name, fn.Complexity, fn.Lines)
			case fn.Exported && (fn.Decl.Recv == nil || !interfaceMethods[name]) && (fn.Decl.Body == nil || fn.Lines >= c.DocLines):
				p.Report(fn.Decl.Type, "exported %s has no doc comment: say what it does for the caller", name)
			}
		}
		for _, t := range f.Types {
			name := t.Spec.Name.Name
			switch {
			case hasText(t.Doc) && ast.IsExported(name):
				docName(p, t.Doc, name)
			case !hasText(t.Doc) && t.Exported:
				p.Report(t.Spec.Name, "exported type %s has no doc comment: say what it is for", name)
			}
		}
	}
}

func docName(p *govibekill.Pass, doc *ast.CommentGroup, name string) {
	words := strings.Fields(doc.Text())
	if len(words) > 1 && (words[0] == "A" || words[0] == "An" || words[0] == "The") {
		words = words[1:]
	}
	if len(words) == 0 || strings.TrimRight(words[0], ".,:") != name {
		p.Report(doc, "doc comment of %s should start with %s", name, name)
	}
}
