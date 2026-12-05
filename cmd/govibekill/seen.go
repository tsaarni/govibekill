package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/tsaarni/govibekill"
)

// seenHints holds the hints that earlier runs with -diff showed, so that an
// agent sees each hint once. It is kept in the git directory, per worktree.
type seenHints struct {
	path string
	keys map[string]bool
}

func loadSeen() (*seenHints, error) {
	out, err := exec.Command("git", "rev-parse", "--git-path", "govibekill-seen").Output()
	if err != nil {
		return nil, fmt.Errorf("git rev-parse --git-path: %w", err)
	}
	return readSeen(strings.TrimSpace(string(out)))
}

// readSeen reads the hints saved at path, if there is a file.
func readSeen(path string) (*seenHints, error) {
	s := &seenHints{path: path, keys: map[string]bool{}}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, k := range strings.Split(string(data), "\n") {
		if k != "" {
			s.keys[k] = true
		}
	}
	return s, nil
}

// numbers in messages, such as line numbers and scores, change with edits
// elsewhere, so keys leave them out.
var numbers = regexp.MustCompile(`[0-9]+`)

// update returns the hints that earlier runs did not show and saves hints as
// shown. Saved hints that inRun could have found again are forgotten.
func (s *seenHints) update(hints []govibekill.Finding, inRun func(check, file string) bool) ([]govibekill.Finding, error) {
	var fresh []govibekill.Finding
	var b strings.Builder
	n := map[string]int{}
	for _, f := range hints {
		// Not the line, which also shifts with edits elsewhere. Repeats of a
		// key are numbered.
		file, _ := filepath.Abs(f.Pos.Filename)
		k := strings.Join([]string{f.Check, file, f.Decl, numbers.ReplaceAllString(f.Msg, "N")}, "\t")
		n[k]++
		k += "\t" + strconv.Itoa(n[k])
		if !s.keys[k] {
			fresh = append(fresh, f)
		}
		b.WriteString(k)
		b.WriteByte('\n')
	}
	for k := range s.keys {
		if check, rest, _ := strings.Cut(k, "\t"); !inRun(check, strings.Split(rest, "\t")[0]) {
			b.WriteString(k)
			b.WriteByte('\n')
		}
	}
	// Written whole and renamed, so that a run at the same time never reads
	// half a file.
	tmp := s.path + ".tmp" + strconv.Itoa(os.Getpid())
	if err := os.WriteFile(tmp, []byte(b.String()), 0o644); err != nil {
		return fresh, err
	}
	return fresh, os.Rename(tmp, s.path)
}
