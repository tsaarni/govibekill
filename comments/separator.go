package comments

import (
	"go/ast"
	"strings"

	"github.com/tsaarni/govibekill"
)

// separator reports comment lines that draw a line out of dashes, equal signs
// or similar, alone or around a title. Indented lines, such as code blocks
// and diagrams, are skipped.
func separator(p *govibekill.Pass) {
	for _, f := range p.Files {
		for _, cg := range f.Comments {
			for _, line := range commentLines(cg) {
				if isSeparator(line) {
					p.Report(cg, "comment draws a separator line: let the code structure show the sections")
					break
				}
			}
		}
	}
}

// commentLines returns the unindented lines of cg without comment markers.
func commentLines(cg *ast.CommentGroup) []string {
	var lines []string
	for _, c := range cg.List {
		if text, ok := strings.CutPrefix(c.Text, "//"); ok {
			if !strings.HasPrefix(text, "\t") && !strings.HasPrefix(text, "  ") {
				lines = append(lines, text)
			}
			continue
		}
		text := strings.TrimSuffix(strings.TrimPrefix(c.Text, "/*"), "*/")
		lines = append(lines, strings.Split(text, "\n")...)
	}
	return lines
}

// isSeparator reports whether line is a run of 3 or more of one of -=*#~_+/,
// or such a run on both sides of a title, as in "--- Helpers ---".
func isSeparator(line string) bool {
	line = strings.TrimSpace(line)
	if line == "" || strings.IndexByte("-=*#~_+/", line[0]) < 0 {
		return false
	}
	c := line[:1]
	title := strings.TrimRight(strings.TrimLeft(line, c), c)
	left := len(line) - len(strings.TrimLeft(line, c))
	right := len(line) - len(strings.TrimRight(line, c))
	if title == "" {
		return left >= 3
	}
	if c == "-" && left == 5 && right == 5 && (strings.HasPrefix(title, "BEGIN ") || strings.HasPrefix(title, "END ")) {
		return false // PEM boundary, such as -----BEGIN CERTIFICATE-----
	}
	return left >= 3 && right >= 3 && !strings.Contains(title, c) && strings.IndexFunc(title, isAlnum) >= 0
}

func isAlnum(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}
