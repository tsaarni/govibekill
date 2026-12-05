package main

import (
	"go/token"
	"path/filepath"
	"testing"

	"github.com/tsaarni/govibekill"
)

// TestSeen runs update as three runs of an agent would.
func TestSeen(t *testing.T) {
	dir := t.TempDir()
	hint := func(file string, line int, msg string) govibekill.Finding {
		return govibekill.Finding{Pos: token.Position{Filename: filepath.Join(dir, file), Line: line}, Check: "similar-func", Msg: msg, Decl: "F"}
	}
	run := func(scope string, hints ...govibekill.Finding) int {
		t.Helper()
		s, err := readSeen(filepath.Join(dir, "seen"))
		if err != nil {
			t.Fatal(err)
		}
		inRun := inRun([]string{filepath.Join(dir, scope)}, []govibekill.Check{{Name: "similar-func"}})
		fresh, err := s.update(hints, inRun)
		if err != nil {
			t.Fatal(err)
		}
		return len(fresh)
	}

	if n := run(".", hint("a/a.go", 3, "F looks like G at b.go:9 (0.72)"), hint("b/b.go", 5, "F is like H")); n != 2 {
		t.Errorf("first run showed %d hints, want 2", n)
	}
	// Lines and numbers in the message moved, and only a/ is checked: b/b.go
	// must stay remembered.
	if n := run("a", hint("a/a.go", 7, "F looks like G at b.go:12 (0.70)")); n != 0 {
		t.Errorf("run of a/ showed %d hints, want 0", n)
	}
	if n := run(".", hint("a/a.go", 7, "F looks like G at b.go:12 (0.70)"), hint("b/b.go", 5, "F is like H")); n != 0 {
		t.Errorf("full run showed %d hints, want 0", n)
	}
	// Gone from a full run, so forgotten: it is new when it comes back.
	run(".", hint("b/b.go", 5, "F is like H"))
	if n := run(".", hint("a/a.go", 7, "F looks like G at b.go:12 (0.70)"), hint("b/b.go", 5, "F is like H")); n != 1 {
		t.Errorf("run after a fix showed %d hints, want 1", n)
	}
}
