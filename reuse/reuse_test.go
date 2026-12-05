package reuse

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tsaarni/govibekill"
)

func TestReuse(t *testing.T) {
	var b strings.Builder
	b.WriteString("package api\n\nimport (\n\t\"example.com/ext\"\n\t\"net/http\"\n)\n\n")
	// Fillers make the callees below rare, and call writeErr as the convention.
	for i := range 60 {
		fmt.Fprintf(&b, "func filler%d(w http.ResponseWriter) {\n\text.F%d()\n", i, i)
		if i < 5 {
			b.WriteString("\twriteErr(w, nil)\n")
		}
		b.WriteString("}\n\n")
	}
	b.WriteString(`func writeErr(w http.ResponseWriter, err error) {
	http.Error(w, err.Error(), 500)
}

func load() {
	ext.Open()
	ext.Parse()
	ext.Check()
	ext.Close()
}

func reload() {
	ext.Open()
	ext.Parse()
	ext.Check()
	ext.Close()
	ext.Notify()
}

func handle(w http.ResponseWriter) {
	http.Error(w, "bad", 400)
}

func process(on bool) {
	ext.A1()
	ext.A2()
	ext.A3()
	ext.A4()
	ext.A5()
	ext.A6()
	if on {
		ext.Open()
		ext.Parse()
		ext.Check()
		ext.Close()
	}
}
`)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "api.go"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := govibekill.Run([]string{dir}, Checks())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range r.Findings {
		got = append(got, fmt.Sprintf("%d: %s (%s)", f.Pos.Line, f.Msg, f.Check))
	}
	want := []string{
		"257: load looks like reload at " + filepath.Base(dir) + "/api.go:264 (0.86, both call ext.Check, ext.Close, ext.Open, ext.Parse): reuse it if it does the same (similar-func)",
		"265: code in reload looks like load at " + filepath.Base(dir) + "/api.go:257 (1.00, both call ext.Check, ext.Close, ext.Open, ext.Parse): reuse it if it does the same (similar-func)",
		"273: direct call to http.Error, which the repository calls through writeErr (5 against 1 direct): use writeErr unless this case differs (wrapper-bypass)",
		"284: code in process looks like load at " + filepath.Base(dir) + "/api.go:257 (1.00, both call ext.Check, ext.Close, ext.Open, ext.Parse): reuse it if it does the same (similar-func)",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
