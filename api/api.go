// Package api checks how a change alters the exported API of packages, for
// names that a change exports without need.
package api

import (
	"go/ast"
	"path/filepath"

	"github.com/tsaarni/govibekill"
)

// Checks returns the API checks. They need the files from before the change,
// so they report nothing without Pass.Changed.
func Checks() []govibekill.Check {
	return []govibekill.Check{
		{Name: "api-new", Doc: "new exported name that no other package uses", Repo: true, Run: apiNew},
	}
}

// apiNew reports exported names that the change adds and no other package
// uses. Packages that only tests import are left out, as their API is likely
// for outside users.
func apiNew(p *govibekill.Pass) {
	if p.Changed == nil {
		return
	}
	imported := map[string]bool{} // import paths, by code outside tests
	used := map[string]bool{}     // import path and name, such as net.Dial
	byDir := map[string][]*govibekill.File{}
	for _, f := range p.Files {
		byDir[filepath.Dir(f.Path)] = append(byDir[filepath.Dir(f.Path)], f)
		for _, path := range f.ImportNames {
			imported[path] = imported[path] || !f.Test
		}
		ast.Inspect(f.File, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if x, ok := sel.X.(*ast.Ident); ok && x.Obj == nil && f.ImportNames[x.Name] != "" {
					used[f.ImportNames[x.Name]+"."+sel.Sel.Name] = true
				}
			}
			return true
		})
	}
	for dir, files := range byDir {
		old := map[string]bool{}
		for _, f := range p.Base(dir) {
			for name := range exports(f) {
				old[name] = true
			}
		}
		for _, f := range files {
			if !imported[f.ImportPath] {
				continue
			}
			for name, id := range exports(f) {
				if !old[name] && !used[f.ImportPath+"."+name] {
					p.Report(id, "%s is new API that no other package uses: unexport it unless it is meant as API", name)
				}
			}
		}
	}
}

// exports returns the exported functions, types, constants and variables
// that f declares, by name. Methods are left out: finding their callers
// needs types.
func exports(f *govibekill.File) map[string]*ast.Ident {
	if f.Test || f.Name.Name == "main" {
		return nil
	}
	out := map[string]*ast.Ident{}
	add := func(id *ast.Ident) {
		if id.IsExported() {
			out[id.Name] = id
		}
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				add(d.Name)
			}
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					add(s.Name)
				case *ast.ValueSpec:
					for _, id := range s.Names {
						add(id)
					}
				}
			}
		}
	}
	return out
}
