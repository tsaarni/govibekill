package patterns

import (
	"go/ast"
	"strings"

	"github.com/tsaarni/govibekill"
)

// getter reports methods named GetX that only return a field. Go names a
// getter X.
func getter(p *govibekill.Pass) {
	for _, f := range code(p) {
		for _, fn := range f.Funcs {
			d := fn.Decl
			name := d.Name.Name
			if d.Recv == nil || len(name) < 4 || !strings.HasPrefix(name, "Get") || !ast.IsExported(name[3:]) {
				continue
			}
			if r, ok := single[*ast.ReturnStmt](d.Body); ok && len(r.Results) == 1 {
				if _, ok := r.Results[0].(*ast.SelectorExpr); ok {
					p.Report(d, "getter %s only returns a field: name it %s", name, name[3:])
				}
			}
		}
	}
}

// passThrough reports functions whose body only calls another function with
// the same parameters in the same order.
func passThrough(p *govibekill.Pass) {
	for _, f := range code(p) {
		for _, fn := range f.Funcs {
			call := bodyCall(fn.Decl.Body)
			if call == nil {
				continue
			}
			params := paramNames(fn.Decl)
			if len(params) == 0 || len(params) != len(call.Args) {
				continue
			}
			same := true
			for i, a := range call.Args {
				if id, ok := a.(*ast.Ident); !ok || id.Name != params[i] {
					same = false
				}
			}
			if same {
				p.Report(fn.Decl, "%s only passes its parameters on to another function", fn.Decl.Name.Name)
			}
		}
	}
}

func singleUseFunc(p *govibekill.Pass) {
	for _, f := range code(p) {
		for _, fn := range f.Funcs {
			name := fn.Decl.Name.Name
			if fn.Decl.Recv == nil && !ast.IsExported(name) && name != "main" && name != "init" && p.Idents[name] == 2 {
				p.Report(fn.Decl.Name, "%s is called from one place only", name)
			}
		}
	}
}

func singleUseConst(p *govibekill.Pass) {
	for _, f := range code(p) {
		for _, s := range specs[*ast.ValueSpec](f, "const") {
			for _, n := range s.Names {
				if !ast.IsExported(n.Name) && n.Name != "_" && p.Idents[n.Name] == 2 {
					p.Report(n, "constant %s is used in one place only", n.Name)
				}
			}
		}
	}
}

// oneImplInterface reports interfaces that exactly one type in the same
// package implements, matched by method names.
func oneImplInterface(p *govibekill.Pass) {
	methods := methodSets(p)
	for _, f := range code(p) {
		for _, s := range specs[*ast.TypeSpec](f, "type") {
			it, ok := s.Type.(*ast.InterfaceType)
			if !ok || len(it.Methods.List) == 0 {
				continue
			}
			var impls []string
			for typ, have := range methods {
				if hasAll(have, it) {
					impls = append(impls, typ)
				}
			}
			if len(impls) == 1 {
				p.Report(s, "interface %s has one implementation in the package, %s", s.Name.Name, impls[0])
			}
		}
	}
}

func emptyStructMethods(p *govibekill.Pass) {
	methods := methodSets(p)
	for _, f := range code(p) {
		for _, s := range specs[*ast.TypeSpec](f, "type") {
			if st, ok := s.Type.(*ast.StructType); ok && len(st.Fields.List) == 0 && len(methods[s.Name.Name]) > 0 {
				p.Report(s, "%s is an empty struct with methods: plain functions may do", s.Name.Name)
			}
		}
	}
}

func boolParam(p *govibekill.Pass) {
	for _, f := range code(p) {
		for _, fn := range f.Funcs {
			for _, field := range fn.Decl.Type.Params.List {
				if id, ok := field.Type.(*ast.Ident); ok && id.Name == "bool" {
					p.Report(fn.Decl.Type, "%s takes a bool parameter", fn.Decl.Name.Name)
					break
				}
			}
		}
	}
}

func manyParams(p *govibekill.Pass) {
	for _, f := range code(p) {
		for _, fn := range f.Funcs {
			if n := len(paramNames(fn.Decl)); n >= 5 {
				p.Report(fn.Decl.Type, "%s has %d parameters", fn.Decl.Name.Name, n)
			}
		}
	}
}

// literalConstructor reports newX functions that only return a composite
// literal, which the caller could write.
func literalConstructor(p *govibekill.Pass) {
	for _, f := range code(p) {
		for _, fn := range f.Funcs {
			if !strings.HasPrefix(strings.ToLower(fn.Decl.Name.Name), "new") {
				continue
			}
			r, ok := single[*ast.ReturnStmt](fn.Decl.Body)
			if !ok || len(r.Results) != 1 {
				continue
			}
			x := r.Results[0]
			if u, ok := x.(*ast.UnaryExpr); ok {
				x = u.X
			}
			if _, ok := x.(*ast.CompositeLit); ok {
				p.Report(fn.Decl, "%s only returns a struct literal", fn.Decl.Name.Name)
			}
		}
	}
}

func utilPackage(p *govibekill.Pass) {
	for _, f := range code(p) {
		switch name := f.Name.Name; name {
		case "util", "utils", "helper", "helpers", "common", "misc":
			p.Report(f.File, "package name %s says nothing about its contents", name)
			return
		}
	}
}

// code returns the files of p that are not tests.
func code(p *govibekill.Pass) []*govibekill.File {
	var files []*govibekill.File
	for _, f := range p.Files {
		if !f.Test {
			files = append(files, f)
		}
	}
	return files
}

// single returns the only statement of body if it has type T.
func single[T ast.Stmt](body *ast.BlockStmt) (T, bool) {
	var zero T
	if body == nil || len(body.List) != 1 {
		return zero, false
	}
	s, ok := body.List[0].(T)
	return s, ok
}

// bodyCall returns the call if body is only a call or returns only a call.
func bodyCall(body *ast.BlockStmt) *ast.CallExpr {
	if r, ok := single[*ast.ReturnStmt](body); ok && len(r.Results) == 1 {
		call, _ := r.Results[0].(*ast.CallExpr)
		return call
	}
	if e, ok := single[*ast.ExprStmt](body); ok {
		call, _ := e.X.(*ast.CallExpr)
		return call
	}
	return nil
}

func paramNames(d *ast.FuncDecl) []string {
	var names []string
	for _, field := range d.Type.Params.List {
		if len(field.Names) == 0 {
			names = append(names, "_")
		}
		for _, n := range field.Names {
			names = append(names, n.Name)
		}
	}
	return names
}

// specs returns the specs of type T in the top-level declarations of f with
// the keyword tok, such as "type" or "const".
func specs[T ast.Spec](f *govibekill.File, tok string) []T {
	var out []T
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok.String() != tok {
			continue
		}
		for _, s := range g.Specs {
			if s, ok := s.(T); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

// methodSets returns the method names of each receiver type in p, by type name.
func methodSets(p *govibekill.Pass) map[string]map[string]bool {
	sets := map[string]map[string]bool{}
	for _, f := range code(p) {
		for _, fn := range f.Funcs {
			if fn.Decl.Recv == nil {
				continue
			}
			typ := fn.Decl.Recv.List[0].Type
			if s, ok := typ.(*ast.StarExpr); ok {
				typ = s.X
			}
			id, ok := typ.(*ast.Ident)
			if !ok {
				continue
			}
			if sets[id.Name] == nil {
				sets[id.Name] = map[string]bool{}
			}
			sets[id.Name][fn.Decl.Name.Name] = true
		}
	}
	return sets
}

func hasAll(have map[string]bool, it *ast.InterfaceType) bool {
	for _, m := range it.Methods.List {
		for _, n := range m.Names {
			if !have[n.Name] {
				return false
			}
		}
	}
	return true
}
