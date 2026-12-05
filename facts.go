package govibekill

import (
	"cmp"
	"go/ast"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// A File is a parsed Go file with facts that checks share. The facts are
// computed once, before any check runs.
type File struct {
	*ast.File
	Path        string
	ImportPath  string            // of the directory, found from go.mod; the directory outside a module
	ImportNames map[string]string // import paths by the names the file uses for them
	Test        bool              // a _test.go file
	Funcs       []*Func
	Types       []*Type
}

// A Func is a function or method declaration with facts about it.
type Func struct {
	Decl       *ast.FuncDecl
	Exported   bool                // part of the package API: exported name and receiver, not in a test or package main
	Lines      int                 // lines from func to the closing brace
	Complexity int                 // cyclomatic complexity, 1 for a function without a body
	Comments   []*ast.CommentGroup // comments inside the body
	CodeLines  map[int]bool        // lines inside the body that have code
}

// A Type is a type declaration with facts about it.
type Type struct {
	Spec     *ast.TypeSpec
	Doc      *ast.CommentGroup // nil if there is none
	Exported bool              // part of the package API, as for Func
}

func newFile(fset *token.FileSet, path, importPath string, f *ast.File) *File {
	file := &File{File: f, Path: path, ImportPath: importPath, ImportNames: map[string]string{}, Test: strings.HasSuffix(path, "_test.go")}
	for _, im := range f.Imports {
		p, _ := strconv.Unquote(im.Path.Value)
		name := filepath.Base(p)
		if im.Name != nil {
			name = im.Name.Name
		}
		file.ImportNames[name] = p
	}
	public := !file.Test && f.Name.Name != "main"
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			file.Funcs = append(file.Funcs, newFunc(fset, f, d, public))
		case *ast.GenDecl:
			for _, s := range d.Specs {
				ts, ok := s.(*ast.TypeSpec)
				if !ok {
					continue
				}
				doc := ts.Doc
				if doc == nil && !d.Lparen.IsValid() {
					doc = d.Doc // a lone type has its doc on the type keyword
				}
				file.Types = append(file.Types, &Type{Spec: ts, Doc: doc, Exported: public && ast.IsExported(ts.Name.Name)})
			}
		}
	}
	return file
}

func newFunc(fset *token.FileSet, f *ast.File, d *ast.FuncDecl, public bool) *Func {
	fn := &Func{
		Decl:       d,
		Exported:   public && ast.IsExported(d.Name.Name) && (d.Recv == nil || ast.IsExported(recvType(d))),
		Lines:      fset.Position(d.End()).Line - fset.Position(d.Pos()).Line + 1,
		Complexity: 1,
		CodeLines:  map[int]bool{},
	}
	if d.Body == nil {
		return fn
	}
	fn.Complexity = complexity(d.Body)
	// f.Comments is sorted by position.
	i := sort.Search(len(f.Comments), func(i int) bool { return f.Comments[i].Pos() > d.Body.Pos() })
	for ; i < len(f.Comments) && f.Comments[i].End() < d.Body.End(); i++ {
		fn.Comments = append(fn.Comments, f.Comments[i])
	}
	for _, s := range d.Body.List {
		ast.Inspect(s, func(n ast.Node) bool {
			if n == nil {
				return false
			}
			fn.CodeLines[fset.Position(n.Pos()).Line] = true
			fn.CodeLines[fset.Position(n.End()).Line] = true
			return true
		})
	}
	return fn
}

func complexity(body ast.Node) int {
	c := 1
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
			c++
		case *ast.CaseClause:
			if n.List != nil {
				c++
			}
		case *ast.CommClause:
			if n.Comm != nil {
				c++
			}
		case *ast.BinaryExpr:
			if n.Op == token.LAND || n.Op == token.LOR {
				c++
			}
		}
		return true
	})
	return c
}

func recvType(fn *ast.FuncDecl) string {
	t := fn.Recv.List[0].Type
	for {
		switch x := t.(type) {
		case *ast.StarExpr:
			t = x.X
		case *ast.IndexExpr:
			t = x.X
		case *ast.IndexListExpr:
			t = x.X
		case *ast.Ident:
			return x.Name
		default:
			return ""
		}
	}
}

// packages caches the import path of each directory, found from the module
// path in the nearest go.mod.
type packages map[string]string

// of returns the import path of dir. Outside a module it returns the
// directory, which no import matches.
func (ps packages) of(dir string) string {
	abs, _ := filepath.Abs(dir)
	return cmp.Or(ps.module(abs), filepath.ToSlash(abs))
}

// module returns the import path of dir, or "" if no go.mod is above it.
func (ps packages) module(dir string) string {
	if p, ok := ps[dir]; ok {
		return p
	}
	p := modulePath(filepath.Join(dir, "go.mod"))
	if parent := filepath.Dir(dir); p == "" && parent != dir {
		if pp := ps.module(parent); pp != "" {
			p = pp + "/" + filepath.Base(dir)
		}
	}
	ps[dir] = p
	return p
}

// modulePath returns the module path declared in the go.mod at name, or ""
// if there is none.
func modulePath(name string) string {
	data, err := os.ReadFile(name)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module"); ok {
			rest, _, _ = strings.Cut(rest, "//")
			if path, err := strconv.Unquote(strings.TrimSpace(rest)); err == nil {
				return path
			}
			return strings.TrimSpace(rest)
		}
	}
	return ""
}
