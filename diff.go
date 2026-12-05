package govibekill

import (
	"bufio"
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Changed holds the lines that differ from a git revision.
type Changed struct {
	lines map[string]map[int]bool // by absolute path, nil for a new file
	paths map[string]string       // file as given to Has, resolved
}

// ChangedSince returns the lines of the working tree that differ from the
// merge base of base and HEAD. Untracked files count as new. It runs git in
// the current directory.
func ChangedSince(base string) (*Changed, error) {
	top, err := git("rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	root := strings.TrimSpace(string(top))
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	mergeBase, err := git("merge-base", base, "HEAD")
	if err != nil {
		return nil, err
	}
	// Fixed prefixes and unquoted paths, whatever the user's git config says.
	diff, err := git("-c", "core.quotePath=false", "diff", "-U0", "--no-color", "--no-ext-diff",
		"--src-prefix=a/", "--dst-prefix=b/", strings.TrimSpace(string(mergeBase)))
	if err != nil {
		return nil, err
	}
	c := &Changed{lines: map[string]map[int]bool{}, paths: map[string]string{}}
	var lines map[int]bool
	sc := bufio.NewScanner(bytes.NewReader(diff))
	sc.Buffer(nil, len(diff)+1)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "+++ "):
			lines = map[int]bool{}
			if name, ok := strings.CutPrefix(line, "+++ b/"); ok {
				c.lines[filepath.Join(root, name)] = lines
			}
		case strings.HasPrefix(line, "@@ "):
			// @@ -a,b +start,count @@; a missing count means 1.
			fields := strings.Fields(line)
			start, count, _ := strings.Cut(strings.TrimPrefix(fields[2], "+"), ",")
			n, err := strconv.Atoi(start)
			if err != nil {
				return nil, fmt.Errorf("git diff: bad hunk %q", line)
			}
			k := 1
			if count != "" {
				k, _ = strconv.Atoi(count)
			}
			for i := n; i < n+k; i++ {
				lines[i] = true
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("git diff: %w", err)
	}
	untracked, err := git("ls-files", "--others", "--exclude-standard", "--full-name", "-z", root)
	if err != nil {
		return nil, err
	}
	for _, name := range strings.Split(string(untracked), "\x00") {
		if name != "" {
			c.lines[filepath.Join(root, name)] = nil
		}
	}
	return c, nil
}

// Has reports whether line of file is changed. A relative file is taken from
// the current directory.
func (c *Changed) Has(file string, line int) bool {
	abs, ok := c.paths[file]
	if !ok {
		abs, _ = filepath.Abs(file)
		if real, err := filepath.EvalSymlinks(abs); err == nil {
			abs = real
		}
		c.paths[file] = abs
	}
	lines, ok := c.lines[abs]
	return ok && (lines == nil || lines[line])
}

func git(args ...string) ([]byte, error) {
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("git %s: %s", strings.Join(args, " "), bytes.TrimSpace(ee.Stderr))
		}
		return nil, err
	}
	return out, nil
}
