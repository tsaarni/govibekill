package comments

import (
	"go/ast"
	"go/token"
	"reflect"
	"strings"

	"github.com/tsaarni/govibekill"
)

// restate reports doc comments that only repeat the names in the declaration
// and one-line comments that only repeat the statement below them.
func restate(p *govibekill.Pass) {
	for _, f := range p.Files {
		for _, fn := range f.Funcs {
			if hasText(fn.Decl.Doc) {
				restateDoc(p, fn.Decl.Doc, fn.Decl)
			}
			for _, cg := range fn.Comments {
				restateLine(p, f.File, cg, fn.CodeLines)
			}
		}
		for _, t := range f.Types {
			if hasText(t.Doc) {
				restateDoc(p, t.Doc, t.Spec)
			}
		}
	}
}

var stopWords = map[string]bool{
	"a": true, "an": true, "and": true, "as": true, "at": true, "be": true, "by": true,
	"for": true, "from": true, "in": true, "into": true, "is": true, "it": true, "its": true,
	"of": true, "on": true, "or": true, "the": true, "then": true, "this": true, "to": true,
	"we": true, "with": true,
}

// Words that a doc comment adds to the names without saying anything new.
var docStopWords = map[string]bool{
	"are": true, "builds": true, "constructs": true, "contains": true, "creates": true,
	"defines": true, "describes": true, "function": true, "given": true, "gets": true,
	"handles": true, "holds": true, "implements": true, "initializes": true, "instance": true,
	"makes": true, "method": true, "object": true, "provided": true, "represents": true,
	"returns": true, "sets": true, "specified": true, "stores": true, "struct": true,
	"that": true, "type": true, "value": true, "which": true,
}

var stmtWords = map[string][]string{
	"return": {"return", "returns"},
	"defer":  {"defer", "defers"},
	"go":     {"start", "starts", "goroutine", "spawn", "launch"},
	"loop":   {"loop", "loops", "iterate", "iterates", "each", "over", "every", "all"},
	"if":     {"check", "checks", "if", "whether"},
	"assign": {"set", "sets", "assign", "store", "save"},
	"inc":    {"increment", "increments", "increase", "add", "one"},
	"dec":    {"decrement", "decrements", "decrease", "subtract", "one"},
	"call":   {"call", "calls", "invoke"},
}

// restateLine reports a one-line comment whose words all appear in the
// identifiers of the statement on the next line, such as "// close the
// connection" above conn.Close().
func restateLine(p *govibekill.Pass, f *ast.File, cg *ast.CommentGroup, code map[int]bool) {
	line := p.Fset.Position(cg.End()).Line
	if len(cg.List) != 1 || !strings.HasPrefix(cg.List[0].Text, "//") || code[line] {
		return
	}
	stmt := stmtAt(p.Fset, f, line+1)
	if stmt == nil {
		return
	}
	// A single word is a label for the lines below, and <, > or = mark a
	// math or code note. Neither repeats the code.
	text := cg.Text()
	if len(strings.Fields(text)) < 2 || strings.ContainsAny(text, "<>=") {
		return
	}
	words := contentWords(text, nil)
	if len(words) == 0 || len(words) > 5 {
		return
	}
	parts := map[string]bool{}
	for _, n := range stmtHead(stmt) {
		for part := range identParts(n) {
			parts[part] = true
		}
	}
	for _, w := range stmtKindWords(stmt) {
		parts[w] = true
	}
	if allMatch(words, parts) {
		p.Report(cg, "comment repeats the code on the next line")
	}
}

// restateDoc reports a doc comment that only repeats the names in the
// declaration, such as "NewServer creates a new server".
func restateDoc(p *govibekill.Pass, doc *ast.CommentGroup, decl ast.Node) {
	parts := map[string]bool{}
	switch d := decl.(type) {
	case *ast.FuncDecl:
		parts = identParts(d.Type)
		for part := range identParts(d.Name) {
			parts[part] = true
		}
		if d.Recv != nil {
			for part := range identParts(d.Recv) {
				parts[part] = true
			}
		}
	case *ast.TypeSpec:
		parts = identParts(d)
	}
	if allMatch(contentWords(doc.Text(), docStopWords), parts) {
		p.Report(doc, "doc comment repeats the names in the declaration: say what it is for")
	}
}

func contentWords(text string, extra map[string]bool) []string {
	var words []string
	for _, w := range splitWords(text) {
		if !stopWords[w] && !extra[w] {
			words = append(words, w)
		}
	}
	return words
}

// identParts returns the lowercased parts of the identifiers in n, outside
// function literals.
func identParts(n ast.Node) map[string]bool {
	parts := map[string]bool{}
	ast.Inspect(n, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		if id, ok := n.(*ast.Ident); ok {
			for _, p := range splitIdent(id.Name) {
				parts[p] = true
			}
		}
		return true
	})
	return parts
}

func allMatch(words []string, parts map[string]bool) bool {
	for _, w := range words {
		if !matchesAny(w, parts) {
			return false
		}
	}
	return true
}

// stmtHead returns the parts of s above its body, such as the condition of an
// if. Matching the body would let a short comment match almost any block.
func stmtHead(s ast.Stmt) []ast.Node {
	var nodes []ast.Node
	add := func(ns ...ast.Node) {
		for _, n := range ns {
			if n != nil && !reflect.ValueOf(n).IsNil() {
				nodes = append(nodes, n)
			}
		}
	}
	switch s := s.(type) {
	case *ast.IfStmt:
		add(s.Init, s.Cond)
	case *ast.ForStmt:
		add(s.Init, s.Cond, s.Post)
	case *ast.RangeStmt:
		add(s.Key, s.Value, s.X)
	case *ast.SwitchStmt:
		add(s.Init, s.Tag)
	case *ast.TypeSwitchStmt:
		add(s.Init, s.Assign)
	case *ast.SelectStmt, *ast.LabeledStmt:
	default:
		add(s)
	}
	return nodes
}

func stmtKindWords(s ast.Stmt) []string {
	var kinds []string
	switch s := s.(type) {
	case *ast.ReturnStmt:
		kinds = []string{"return"}
	case *ast.DeferStmt:
		kinds = []string{"defer", "call"}
	case *ast.GoStmt:
		kinds = []string{"go", "call"}
	case *ast.ForStmt, *ast.RangeStmt:
		kinds = []string{"loop"}
	case *ast.IfStmt:
		kinds = []string{"if"}
	case *ast.AssignStmt:
		kinds = []string{"assign"}
		if _, ok := s.Rhs[0].(*ast.CallExpr); ok {
			kinds = append(kinds, "call")
		}
	case *ast.IncDecStmt:
		kinds = []string{"inc"}
		if s.Tok == token.DEC {
			kinds = []string{"dec"}
		}
	case *ast.ExprStmt:
		kinds = []string{"call"}
	}
	var words []string
	for _, k := range kinds {
		words = append(words, stmtWords[k]...)
	}
	return words
}

// matchesAny reports whether w equals one of parts or one is a prefix of the
// other, if the prefix has 3 or more letters. A trailing s is ignored.
func matchesAny(w string, parts map[string]bool) bool {
	w = strings.TrimSuffix(w, "s")
	for p := range parts {
		p = strings.TrimSuffix(p, "s")
		if w == p || len(p) >= 3 && strings.HasPrefix(w, p) || len(w) >= 3 && strings.HasPrefix(p, w) {
			return true
		}
	}
	return false
}

func splitWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	})
}

func splitIdent(name string) []string {
	var parts []string
	start := 0
	for i := 1; i < len(name); i++ {
		lower := name[i-1] >= 'a' && name[i-1] <= 'z'
		if lower && name[i] >= 'A' && name[i] <= 'Z' || name[i] == '_' {
			parts = append(parts, name[start:i])
			start = i
		}
	}
	parts = append(parts, name[start:])
	for i, p := range parts {
		parts[i] = strings.ToLower(strings.Trim(p, "_"))
	}
	return parts
}

func stmtAt(fset *token.FileSet, f *ast.File, line int) ast.Stmt {
	var found ast.Stmt
	ast.Inspect(f, func(n ast.Node) bool {
		if found != nil || n == nil {
			return false
		}
		if fset.Position(n.End()).Line < line || fset.Position(n.Pos()).Line > line {
			return false
		}
		if s, ok := n.(ast.Stmt); ok && fset.Position(s.Pos()).Line == line {
			if _, block := s.(*ast.BlockStmt); !block {
				found = s
				return false
			}
		}
		return true
	})
	return found
}
