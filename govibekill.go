// Package govibekill runs checks over Go source trees. A check gets the parsed
// files of one directory at a time, or of the whole run, and reports findings.
package govibekill

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// A Check inspects the files of one directory. Name tags its findings.
type Check struct {
	Name string
	Run  func(*Pass)
	Repo bool // run once with the files of all directories, such as to compare across packages
}

// A Finding is one problem reported by a check. It spans the lines from Pos
// to End, such as a whole comment or function.
type Finding struct {
	Pos   token.Position
	End   token.Position
	Check string
	Msg   string
}

func (f Finding) String() string {
	return fmt.Sprintf("%s: %s (%s)", f.Pos, f.Msg, f.Check)
}

// A Pass holds the parsed files of one directory, sorted by name, for a check.
// Files may belong to more than one package, such as foo and foo_test.
type Pass struct {
	Fset  *token.FileSet
	Files []*File
	// Idents counts each identifier name in the directory, declarations
	// included. Names are not resolved, so shadowed names count together.
	Idents map[string]int

	check    string
	findings []Finding
}

// Report adds a finding at n. The span of n decides whether the finding is
// kept by Result.Filter, so pass the node that the finding is about.
func (p *Pass) Report(n ast.Node, format string, args ...any) {
	p.findings = append(p.findings, Finding{p.Fset.Position(n.Pos()), p.Fset.Position(n.End()), p.check, fmt.Sprintf(format, args...)})
}

func (p *Pass) run(checks []Check, repo bool) []Finding {
	for _, c := range checks {
		if c.Repo == repo {
			p.check = c.Name
			c.Run(p)
		}
	}
	return p.findings
}

// A Result holds the findings of Run, sorted by position.
type Result struct {
	Findings []Finding
	Funcs    int // functions outside test files, the base for Rate

	funcs []span
}

type span struct {
	file       string
	start, end int
}

// Filter keeps the findings that have a line for which keep returns true, and
// counts only the functions that have such a line.
func (r *Result) Filter(keep func(file string, line int) bool) {
	touched := func(s span) bool {
		for line := s.start; line <= s.end; line++ {
			if keep(s.file, line) {
				return true
			}
		}
		return false
	}
	r.Findings = slices.DeleteFunc(r.Findings, func(f Finding) bool {
		return !touched(span{f.Pos.Filename, f.Pos.Line, f.End.Line})
	})
	r.funcs = slices.DeleteFunc(r.funcs, func(s span) bool { return !touched(s) })
	r.Funcs = len(r.funcs)
}

// Rate returns the findings of check per 100 functions.
func (r *Result) Rate(check string) float64 {
	n := 0
	for _, f := range r.Findings {
		if f.Check == check {
			n++
		}
	}
	return 100 * float64(n) / float64(max(r.Funcs, 1))
}

// Run walks each root and runs the checks on every directory with Go files,
// skipping testdata, vendor, hidden directories and generated files. It fails
// if there are no Go files.
func Run(roots []string, checks []Check) (*Result, error) {
	dirs := map[string][]string{}
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				name := d.Name()
				if path != root && (name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".")) {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(path, ".go") {
				dirs[filepath.Dir(path)] = append(dirs[filepath.Dir(path)], path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if len(dirs) == 0 {
		return nil, fmt.Errorf("no Go files in %s", strings.Join(roots, ", "))
	}

	r := &Result{}
	fset := token.NewFileSet()
	repo := &Pass{Fset: fset, Idents: map[string]int{}}
	for _, dir := range slices.Sorted(maps.Keys(dirs)) {
		paths := dirs[dir]
		slices.Sort(paths)
		p := &Pass{Fset: fset, Idents: map[string]int{}}
		for _, path := range paths {
			f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
			if err != nil {
				return nil, err
			}
			if ast.IsGenerated(f) {
				continue
			}
			file := newFile(fset, path, f)
			p.Files = append(p.Files, file)
			if !file.Test {
				for _, fn := range file.Funcs {
					r.funcs = append(r.funcs, span{path, fset.Position(fn.Decl.Pos()).Line, fset.Position(fn.Decl.End()).Line})
				}
				r.Funcs = len(r.funcs)
			}
			ast.Inspect(f, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok {
					p.Idents[id.Name]++
					repo.Idents[id.Name]++
				}
				return true
			})
		}
		repo.Files = append(repo.Files, p.Files...)
		r.Findings = append(r.Findings, p.run(checks, false)...)
	}
	r.Findings = append(r.Findings, repo.run(checks, true)...)

	slices.SortFunc(r.Findings, func(a, b Finding) int {
		return cmp.Or(
			cmp.Compare(a.Pos.Filename, b.Pos.Filename),
			cmp.Compare(a.Pos.Line, b.Pos.Line),
			cmp.Compare(a.Pos.Column, b.Pos.Column),
			cmp.Compare(a.Check, b.Check),
			cmp.Compare(a.Msg, b.Msg),
		)
	})
	return r, nil
}
