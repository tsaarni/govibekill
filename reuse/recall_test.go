package reuse

import (
	"cmp"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/tsaarni/govibekill"
)

// TestRecall copies the callees of each function W into its callers and
// checks whether each caller then looks like W. GOVIBEKILL_CORPUS lists the
// directories, colon-separated.
func TestRecall(t *testing.T) {
	corpus := os.Getenv("GOVIBEKILL_CORPUS")
	if corpus == "" {
		t.Skip("GOVIBEKILL_CORPUS is not set")
	}
	var ix *index
	capture := govibekill.Check{Name: "capture", Repo: true, Run: func(p *govibekill.Pass) { ix = newIndex(p) }}
	if _, err := govibekill.Run(strings.Split(corpus, ":"), []govibekill.Check{capture}, nil); err != nil {
		t.Fatal(err)
	}
	reported := 0
	for i, x := range ix.fns {
		if _, _, m := ix.bestPart(x, i); m.fn >= 0 && m.score >= minScore {
			reported++
		}
	}
	t.Logf("%d functions, unchanged ones reported %.1f per 100", len(ix.fns), pct(reported, len(ix.fns)))
	// Real copies come with error handling and logging, so each gets the two
	// most common calls of the corpus too.
	common := slices.SortedFunc(maps.Keys(ix.df), func(a, b string) int { return cmp.Or(ix.df[b]-ix.df[a], strings.Compare(a, b)) })[:2]
	// A partial copy leaves out every third callee. A copy is a part if it is
	// in a block or at most maxRun statements long.
	for _, v := range []struct{ partial, inBlock bool }{{false, false}, {true, false}, {false, true}, {true, true}} {
		cases, found := 0, 0
		for w, wf := range ix.fns {
			if wf.decl.Recv != nil || ix.informativeUses(wf) < minShared {
				continue
			}
			for f, ff := range ix.fns {
				if f == w || ff.calls[wf.key] == nil {
					continue
				}
				copied := map[string]bool{common[0]: true, common[1]: true}
				for i, k := range slices.Sorted(maps.Keys(wf.uses)) {
					if !v.partial || i%3 != 2 {
						copied[k] = true
					}
				}
				x := &fn{decl: ff.decl, key: ff.key, calls: maps.Clone(ff.calls), uses: maps.Clone(ff.uses), parts: ff.parts}
				delete(x.calls, wf.key)
				maps.Copy(x.uses, copied)
				if v.inBlock || len(wf.decl.Body.List) <= maxRun {
					x.parts = append(slices.Clip(x.parts), part{nil, copied})
				}
				cases++
				if _, _, m := ix.bestPart(x, f); m.fn == w && m.score >= minScore {
					found++
				}
			}
		}
		t.Logf("  partial=%-5v inBlock=%-5v copies %d: reported %.0f%%", v.partial, v.inBlock, cases, pct(found, cases))
	}
}

func (ix *index) informativeUses(x *fn) int {
	n := 0
	for k := range x.uses {
		if ix.informative(k) {
			n++
		}
	}
	return n
}

func pct(a, b int) float64 {
	return 100 * float64(a) / float64(max(b, 1))
}
