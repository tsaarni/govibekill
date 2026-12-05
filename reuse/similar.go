package reuse

import (
	"cmp"
	"go/ast"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"github.com/tsaarni/govibekill"
)

const (
	minScore  = 0.7 // shared callee weight relative to the weights of both functions
	minShared = 3   // informative uses in common, so that tiny functions do not match
)

// similar reports functions, or parts of them, that call mostly the same
// rare external functions as another function. Each function is reported
// once, at its best match.
func similar(p *govibekill.Pass, ix *index) {
	for i, x := range ix.fns {
		node, uses, m := ix.bestPart(x, i)
		if m.fn < 0 || m.score < minScore {
			continue
		}
		y := ix.fns[m.fn]
		pos := p.Fset.Position(y.decl.Pos())
		what := x.decl.Name.Name
		if node != ast.Node(x.decl) {
			what = "code in " + what
		}
		p.Report(node, "%s looks like %s at %s:%d (%.2f, both call %s): reuse it if it does the same",
			what, y.decl.Name.Name, shortPath(pos.Filename), pos.Line, m.score, ix.shared(uses, y.uses, 4))
	}
}

type match struct {
	fn    int // index in ix.fns, -1 for none
	score float64
}

// bestPart returns the part of x, the whole function or one of its parts,
// that is most similar to another function, with its uses and the match.
func (ix *index) bestPart(x *fn, skip int) (ast.Node, map[string]bool, match) {
	node, uses, m := ast.Node(x.decl), x.uses, ix.best(x.uses, x.calls, skip)
	for _, b := range x.parts {
		if bm := ix.best(b.uses, x.calls, skip); bm.score > m.score {
			node, uses, m = b.node, b.uses, bm
		}
	}
	return node, uses, m
}

// best returns the function most similar to uses, other than skip and the
// functions in calls. The score is the shared callee weight over the
// geometric mean of both weights.
func (ix *index) best(uses map[string]bool, calls map[string][]*ast.CallExpr, skip int) match {
	shared := map[int]float64{}
	common := map[int]int{}
	specific := map[int]bool{} // shares an informative use outside generic packages
	for k := range uses {
		for _, j := range ix.byUse[k] {
			if j != skip && calls[ix.fns[j].key] == nil {
				shared[j] += ix.weight[k]
				if ix.informative(k) {
					common[j]++
					specific[j] = specific[j] || !isGeneric(k)
				}
			}
		}
	}
	m := match{-1, 0}
	for _, j := range slices.Sorted(maps.Keys(shared)) {
		if common[j] < minShared || !specific[j] {
			continue
		}
		if s := shared[j] / math.Sqrt(ix.total(ix.fns[j].uses)*ix.total(uses)); s > m.score {
			m = match{j, s}
		}
	}
	return m
}

func (ix *index) total(uses map[string]bool) float64 {
	var sum float64
	for k := range uses {
		sum += ix.weight[k]
	}
	return sum
}

// shared returns the n rarest callees in both a and b.
func (ix *index) shared(a, b map[string]bool, n int) string {
	var keys []string
	for k := range b {
		if a[k] {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(x, y string) int {
		return cmp.Or(cmp.Compare(ix.weight[y], ix.weight[x]), cmp.Compare(x, y))
	})
	names := make([]string, min(n, len(keys)))
	for i := range names {
		names[i] = short(keys[i])
	}
	return strings.Join(names, ", ")
}

// shortPath returns the directory and name of a file, such as api/api.go.
func shortPath(path string) string {
	return filepath.Join(filepath.Base(filepath.Dir(path)), filepath.Base(path))
}
