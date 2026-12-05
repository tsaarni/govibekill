// Package comments checks that Go comments are present where a reader needs
// them and short everywhere else.
package comments

import (
	"go/ast"
	"strings"

	"github.com/tsaarni/govibekill"
)

// Config holds the limits of the comment checks. Use Default as the base.
type Config struct {
	Complexity   int     `yaml:"complexity"`     // functions at or above this cyclomatic complexity need a doc comment
	FuncLines    int     `yaml:"func-lines"`     // functions with at least this many lines need a doc comment
	DocWords     int     `yaml:"doc-words"`      // max words in a doc comment
	LongDocWords int     `yaml:"long-doc-words"` // max words in the doc comment of a complex function
	PkgDocWords  int     `yaml:"pkg-doc-words"`  // max words in a package comment
	BodyWords    int     `yaml:"body-words"`     // max words in a comment inside a function
	FileDensity  float64 `yaml:"file-density"`   // max ratio of comment lines to code lines inside the functions of a file
	FuncDensity  float64 `yaml:"func-density"`   // max ratio of comment lines to code lines inside a function
	MinFileCode  int     `yaml:"min-file-code"`  // files with fewer code lines in functions skip the file density check
	FreeLines    int     `yaml:"free-lines"`     // comment lines a function may have regardless of its density
	DocLines     int     `yaml:"doc-lines"`      // exported functions shorter than this many lines need no doc comment
}

// Default returns the limits that the govibekill command uses.
func Default() Config {
	return Config{
		Complexity:   20,
		FuncLines:    80,
		DocWords:     30,
		LongDocWords: 60,
		PkgDocWords:  80,
		BodyWords:    25,
		FileDensity:  0.10,
		FuncDensity:  0.25,
		MinFileCode:  40,
		FreeLines:    2,
		DocLines:     8,
	}
}

// Checks returns the comment checks with the limits in cfg.
func Checks(cfg Config) []govibekill.Check {
	return []govibekill.Check{
		{Name: "pkgdoc", Run: pkgDoc},
		{Name: "doc", Run: cfg.doc},
		{Name: "words", Run: cfg.words},
		{Name: "density", Run: cfg.density},
		{Name: "restate", Run: restate},
		{Name: "separator", Run: separator},
	}
}

// complex reports whether fn is complex or long enough that a reader needs a
// doc comment. Test functions are never complex.
func (c Config) complex(f *govibekill.File, fn *govibekill.Func) bool {
	return !f.Test && fn.Decl.Body != nil && (fn.Complexity >= c.Complexity || fn.Lines >= c.FuncLines)
}

func hasText(cg *ast.CommentGroup) bool {
	return cg != nil && strings.TrimSpace(cg.Text()) != ""
}
