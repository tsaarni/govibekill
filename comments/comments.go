// Package comments checks that Go comments are present where a reader needs
// them and short everywhere else.
package comments

import (
	"go/ast"
	"strings"

	"github.com/tsaarni/govibekill"
)

// Config holds the settings of the comment checks, by check name. Use
// Default as the base.
type Config struct {
	Doc     DocConfig     `yaml:"doc"`
	Length  LengthConfig  `yaml:"comment-length"`
	Density DensityConfig `yaml:"comment-density"`
}

// DocConfig says when a function needs a doc comment: at least Complexity,
// at least Lines, or at least ExportedLines if it is exported.
type DocConfig struct {
	Complexity    int `yaml:"complexity"`
	Lines         int `yaml:"lines"`
	ExportedLines int `yaml:"exported-lines"`
}

// LengthConfig holds the max words of a comment by its place.
type LengthConfig struct {
	Doc        int `yaml:"doc"`
	ComplexDoc int `yaml:"complex-doc"` // doc comment of a function that needs one by complexity or lines
	PackageDoc int `yaml:"package-doc"`
	Body       int `yaml:"body"` // comment inside a function
}

// DensityConfig holds the max comment lines per code line inside functions.
type DensityConfig struct {
	Func         float64 `yaml:"func"`
	File         float64 `yaml:"file"`
	FreeLines    int     `yaml:"free-lines"`     // a function may have this many regardless
	FileMinLines int     `yaml:"file-min-lines"` // files with fewer code lines in functions skip the file ratio
}

// Default returns the settings that the govibekill command uses.
func Default() Config {
	return Config{
		Doc:     DocConfig{Complexity: 20, Lines: 80, ExportedLines: 8},
		Length:  LengthConfig{Doc: 30, ComplexDoc: 60, PackageDoc: 80, Body: 25},
		Density: DensityConfig{Func: 0.25, File: 0.10, FreeLines: 2, FileMinLines: 40},
	}
}

// Checks returns the comment checks with the settings in cfg.
func Checks(cfg Config) []govibekill.Check {
	return []govibekill.Check{
		{Name: "package-doc", Run: pkgDoc},
		{Name: "doc", Run: cfg.doc},
		{Name: "comment-length", Run: cfg.length},
		{Name: "comment-density", Run: cfg.density},
		{Name: "restate", Run: restate},
		{Name: "separator", Run: separator},
	}
}

// complex reports whether fn is complex or long enough that a reader needs a
// doc comment. Test functions are never complex.
func (c Config) complex(f *govibekill.File, fn *govibekill.Func) bool {
	return !f.Test && fn.Decl.Body != nil && (fn.Complexity >= c.Doc.Complexity || fn.Lines >= c.Doc.Lines)
}

func hasText(cg *ast.CommentGroup) bool {
	return cg != nil && strings.TrimSpace(cg.Text()) != ""
}
