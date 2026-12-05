package reuse

import (
	"go/ast"
	"strings"

	"github.com/tsaarni/govibekill"
)

const (
	maxWrapperStmts = 5 // a wrapper is a short function
	minWrapperUses  = 5 // calls to the wrapper before it counts as the convention
	minWrapperRatio = 5 // calls to the wrapper per direct call to what it wraps
)

// wrapperBypass reports direct calls to a function that the repository
// mostly calls through a short wrapper the caller can use. Methods are left
// out, since their callee names are ambiguous.
func wrapperBypass(p *govibekill.Pass, ix *index) {
	callCounts := map[string]int{}
	for _, x := range ix.fns {
		for k, sites := range x.calls {
			callCounts[k] += len(sites)
		}
	}
	for _, w := range ix.fns {
		if w.decl.Recv != nil || len(w.decl.Body.List) > maxWrapperStmts || callCounts[w.key] < minWrapperUses {
			continue
		}
		for c := range w.calls {
			if strings.HasPrefix(c, ".") || c == w.key {
				continue
			}
			direct := callCounts[c] - len(w.calls[c])
			if direct == 0 || callCounts[w.key] < minWrapperRatio*direct {
				continue
			}
			for _, x := range ix.fns {
				if x == w || x.pkg != w.pkg && !ast.IsExported(w.decl.Name.Name) {
					continue
				}
				name := w.decl.Name.Name
				if x.pkg != w.pkg {
					name = short(w.key)
				}
				for _, call := range x.calls[c] {
					p.Report(call, "direct call to %s, which the repository calls through %s (%d against %d direct): use %s unless this case differs",
						short(c), name, callCounts[w.key], direct, name)
				}
			}
		}
	}
}
