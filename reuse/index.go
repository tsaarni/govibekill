// Package reuse finds code that may repeat code the repository already has:
// functions that call the same rare external functions as another, and
// direct calls to a function that the repository usually calls through a
// wrapper.
package reuse

import (
	"go/ast"
	"go/token"
	"maps"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/tsaarni/govibekill"
)

const (
	maxShare = 0.05 // share of functions above which a use is too common to count toward minShared
	maxDF    = 100  // uses in more functions are too common to find candidates through
)

// Checks returns the reuse checks. They compare across packages, so they see
// all files of the run at once, and share one index per run.
func Checks() []govibekill.Check {
	var ix *index
	var last *govibekill.Pass
	get := func(p *govibekill.Pass) *index {
		if p != last {
			ix, last = newIndex(p), p
		}
		return ix
	}
	return []govibekill.Check{
		{Name: "similar-func", Doc: "function that looks like one the repository already has", Repo: true, Run: func(p *govibekill.Pass) { similar(p, get(p)) }},
		{Name: "wrapper-bypass", Doc: "direct call to a function that the repository mostly calls through a short wrapper", Repo: true, Run: func(p *govibekill.Pass) { wrapperBypass(p, get(p)) }},
	}
}

// A fn is a function outside tests.
type fn struct {
	decl  *ast.FuncDecl
	pkg   string                     // import path of the package
	key   string                     // the name callers use, as in calls
	calls map[string][]*ast.CallExpr // call sites by callee key
	uses  map[string]bool            // callees from outside the run

	// parts are blocks and runs of consecutive statements with at least
	// minShared uses, since a copy of another function sits in one.
	parts []part
}

// A part is a block, such as the body of an if, or a run of statements.
type part struct {
	node ast.Node
	uses map[string]bool
}

const maxRun = 8 // longest run of statements indexed as a part

// An index holds the functions of a run and how rare each use is.
type index struct {
	fns    []*fn
	df     map[string]int     // functions with each use
	weight map[string]float64 // -log of the share of functions with the use
	byUse  map[string][]int   // functions with each use, for uses in at most maxDF functions
}

func newIndex(p *govibekill.Pass) *index {
	local := localNames(p)
	ix := &index{df: map[string]int{}, weight: map[string]float64{}, byUse: map[string][]int{}}
	for _, f := range p.Files {
		if f.Test {
			continue
		}
		imports, dir := f.ImportNames, f.ImportPath
		for _, d := range f.Funcs {
			if d.Decl.Body == nil {
				continue
			}
			x := &fn{decl: d.Decl, pkg: dir, key: funcKey(dir, d.Decl), calls: map[string][]*ast.CallExpr{}, uses: map[string]bool{}}
			ast.Inspect(d.Decl.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					if k := calleeKey(call, dir, imports); k != "" {
						x.calls[k] = append(x.calls[k], call)
					}
				}
				return true
			})
			x.uses = usesIn(d.Decl.Body, dir, imports, local)
			x.parts = parts(d.Decl.Body, len(x.uses), func(n ast.Node) map[string]bool { return usesIn(n, dir, imports, local) })
			for k := range x.uses {
				ix.df[k]++
			}
			ix.fns = append(ix.fns, x)
		}
	}
	for k, n := range ix.df {
		ix.weight[k] = -math.Log(float64(n) / float64(len(ix.fns)))
	}
	for i, x := range ix.fns {
		for k := range x.uses {
			if ix.df[k] <= maxDF {
				ix.byUse[k] = append(ix.byUse[k], i)
			}
		}
	}
	return ix
}

// parts returns the blocks and runs of 2 to maxRun statements in body that
// have at least minShared uses. Each use set is kept once, at its first place.
func parts(body *ast.BlockStmt, all int, uses func(ast.Node) map[string]bool) []part {
	var out []part
	seen := map[string]bool{}
	add := func(n ast.Node, u map[string]bool) {
		key := strings.Join(slices.Sorted(maps.Keys(u)), " ")
		if len(u) >= minShared && len(u) < all && !seen[key] {
			seen[key] = true
			out = append(out, part{n, u})
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		var list []ast.Stmt
		switch n := n.(type) {
		case *ast.BlockStmt:
			list = n.List
		case *ast.CaseClause:
			list = n.Body
		case *ast.CommClause:
			list = n.Body
		default:
			return true
		}
		stmts := make([]map[string]bool, len(list))
		for i, s := range list {
			stmts[i] = uses(s)
		}
		for i := range list {
			u := map[string]bool{}
			for j := i; j < min(i+maxRun, len(list)); j++ {
				maps.Copy(u, stmts[j])
				if j > i {
					add(run{list[i], list[j]}, maps.Clone(u))
				}
			}
		}
		if n != body {
			add(n, uses(n))
		}
		return true
	})
	return out
}

// A run spans the statements from first to last.
type run struct{ first, last ast.Node }

func (r run) Pos() token.Pos { return r.first.Pos() }
func (r run) End() token.Pos { return r.last.End() }

// usesIn returns the callees from outside the run that are called in n.
func usesIn(n ast.Node, dir string, imports map[string]string, local map[string]bool) map[string]bool {
	uses := map[string]bool{}
	ast.Inspect(n, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if k := calleeKey(call, dir, imports); k != "" && !local[k] {
				uses[k] = true
			}
		}
		return true
	})
	return uses
}

// informative reports whether a use is rare enough to count toward a match.
// A use of two functions always is, so that small repositories can match.
func (ix *index) informative(use string) bool {
	n := ix.df[use]
	return n <= 2 || float64(n) <= maxShare*float64(len(ix.fns))
}

// localNames returns the keys of the functions, methods and struct fields
// declared in the run. Calling the same helper is reuse, not repetition.
func localNames(p *govibekill.Pass) map[string]bool {
	local := map[string]bool{}
	for _, f := range p.Files {
		dir := f.ImportPath
		for _, d := range f.Funcs {
			local[funcKey(dir, d.Decl)] = true
		}
		ast.Inspect(f.File, func(n ast.Node) bool {
			if st, ok := n.(*ast.StructType); ok {
				for _, field := range st.Fields.List {
					for _, name := range field.Names {
						local["."+name.Name] = true
					}
				}
			}
			return true
		})
	}
	return local
}

func funcKey(dir string, d *ast.FuncDecl) string {
	if d.Recv != nil {
		return "." + d.Name.Name
	}
	return dir + "." + d.Name.Name
}

// calleeKey names the callee without type information: "pkg.F" for a
// function in the package with import path pkg, ".M" for a method, and ""
// for builtins, function variables and others.
func calleeKey(call *ast.CallExpr, pkg string, imports map[string]string) string {
	switch f := call.Fun.(type) {
	case *ast.Ident:
		if builtins[f.Name] || f.Obj != nil && f.Obj.Kind == ast.Var {
			return ""
		}
		return pkg + "." + f.Name
	case *ast.SelectorExpr:
		if x, ok := f.X.(*ast.Ident); ok && x.Obj == nil {
			if path, ok := imports[x.Name]; ok {
				return path + "." + f.Sel.Name
			}
		}
		return "." + f.Sel.Name
	}
	return ""
}

var builtins = map[string]bool{
	"append": true, "cap": true, "clear": true, "close": true, "complex": true, "copy": true,
	"delete": true, "imag": true, "len": true, "make": true, "max": true, "min": true, "new": true,
	"panic": true, "print": true, "println": true, "real": true, "recover": true,
	"bool": true, "byte": true, "error": true, "float32": true, "float64": true, "int": true,
	"int8": true, "int16": true, "int32": true, "int64": true, "rune": true, "string": true,
	"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true, "uintptr": true,
	"any": true,
}

// short returns key with the package path cut to its last element, such as
// netip.AddrFrom for net/netip.AddrFrom, for messages.
func short(key string) string {
	i := strings.LastIndex(key, ".")
	if i <= 0 {
		return key
	}
	return path.Base(key[:i]) + key[i:]
}

// generic packages are language plumbing. Calls to them alone do not make
// two functions alike.
var generic = map[string]bool{
	"cmp": true, "errors": true, "fmt": true, "maps": true, "slices": true, "sort": true,
}

// isGeneric reports whether key is a function of a generic package.
func isGeneric(key string) bool {
	i := strings.LastIndex(key, ".")
	return i > 0 && generic[key[:i]]
}
