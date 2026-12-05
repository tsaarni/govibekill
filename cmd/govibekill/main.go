// Govibekill checks Go code for comments that are missing, too long or only
// repeat the code, and for code patterns that agents overuse.
//
// Usage:
//
//	govibekill [flags] [dir...]
//
// Each dir, by default ".", is walked recursively. Checks are set in a YAML
// file; -defaults prints the defaults and -checks lists the checks. The exit
// code is 1 if a check set to error finds something, 2 on errors.
package main

import (
	"bytes"
	"cmp"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/tsaarni/govibekill"
	"github.com/tsaarni/govibekill/api"
	"github.com/tsaarni/govibekill/comments"
	"github.com/tsaarni/govibekill/patterns"
	"github.com/tsaarni/govibekill/reuse"
)

//go:embed default.yaml
var defaultConfig []byte

type config struct {
	Checks   map[string]string `yaml:"checks"`   // error, hint or off
	Settings comments.Config   `yaml:"settings"` // by check name
}

func main() {
	configPath := flag.String("config", "", "YAML file with checks and settings (default .govibekill.yaml if it exists)")
	defaults := flag.Bool("defaults", false, "print the default configuration and exit")
	list := flag.Bool("checks", false, "list the checks with their settings and descriptions, and exit")
	disable := flag.String("disable", "", "comma-separated checks to skip")
	verbose := flag.Bool("v", false, "also list hints without -diff")
	diff := flag.String("diff", "", "check only lines changed since the merge base of this git revision and HEAD: HEAD for the uncommitted change, main for the branch")
	all := flag.Bool("all", false, "with -diff, also repeat the hints that earlier runs showed")
	flag.Parse()
	if *defaults {
		os.Stdout.Write(defaultConfig)
		return
	}

	cfg, err := load(*configPath)
	if err != nil {
		fail(err)
	}
	if *list {
		for _, c := range allChecks(cfg) {
			fmt.Printf("%-22s %-6s %s\n", c.Name, cfg.Checks[c.Name], c.Doc)
		}
		return
	}
	for _, name := range strings.Split(*disable, ",") {
		if name = strings.TrimSpace(name); name != "" {
			cfg.Checks[name] = "off"
		}
	}
	checks, err := enabled(allChecks(cfg), cfg.Checks)
	if err != nil {
		fail(err)
	}
	var changed *govibekill.Changed
	var seen *seenHints
	if *diff != "" {
		if changed, err = govibekill.ChangedSince(*diff); err != nil {
			fail(err)
		}
		if seen, err = loadSeen(); err != nil {
			fail(err)
		}
	}
	dirs := roots(flag.Args())
	r, err := govibekill.Run(dirs, checks, changed)
	if err != nil {
		fail(err)
	}
	if !report(r, checks, cfg.Checks, *verbose || *diff != "", seen, inRun(dirs, checks), *all) {
		os.Exit(1)
	}
}

func allChecks(cfg *config) []govibekill.Check {
	return slices.Concat(comments.Checks(cfg.Settings), patterns.Checks(), reuse.Checks(), api.Checks())
}

// roots returns the directories to walk. Dirs are walked recursively anyway,
// so the Go pattern dir/... means dir, and no arguments means ".".
func roots(args []string) []string {
	if len(args) == 0 {
		return []string{"."}
	}
	dirs := make([]string, len(args))
	for i, a := range args {
		dirs[i] = cmp.Or(strings.TrimSuffix(strings.TrimSuffix(a, "..."), "/"), ".")
	}
	return dirs
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}

// load reads the defaults and then the file at path over them. With an empty
// path, .govibekill.yaml is read if it exists.
func load(path string) (*config, error) {
	cfg := &config{}
	if err := yaml.Unmarshal(defaultConfig, cfg); err != nil {
		return nil, err
	}
	name := path
	if name == "" {
		name = ".govibekill.yaml"
	}
	data, err := os.ReadFile(name)
	if path == "" && errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true) // a misspelled setting is an error, not a default
	if err := dec.Decode(cfg); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return cfg, nil
}

// enabled returns the checks that are not off. An unknown check name or
// setting is an error, so that a typo does not go unnoticed.
func enabled(checks []govibekill.Check, limits map[string]string) ([]govibekill.Check, error) {
	known := map[string]bool{}
	var out []govibekill.Check
	for _, c := range checks {
		known[c.Name] = true
		if limits[c.Name] != "off" {
			out = append(out, c)
		}
	}
	for name, limit := range limits {
		if !known[name] {
			return nil, fmt.Errorf("unknown check %q", name)
		}
		if limit != "error" && limit != "hint" && limit != "off" {
			return nil, fmt.Errorf("check %s: %q is not error, hint or off", name, limit)
		}
	}
	return out, nil
}

// inRun returns whether a run of checks over dirs could report a finding of
// check in file, which is absolute.
func inRun(dirs []string, checks []govibekill.Check) func(check, file string) bool {
	return func(check, file string) bool {
		if !slices.ContainsFunc(checks, func(c govibekill.Check) bool { return c.Name == check }) {
			return false
		}
		return slices.ContainsFunc(dirs, func(dir string) bool {
			abs, err := filepath.Abs(dir)
			rel, err2 := filepath.Rel(abs, file)
			return err == nil && err2 == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
		})
	}
}

// report prints errors, hints if hints is true, and a summary, and reports
// whether there were no errors. Hints in seen are left out unless all.
func report(r *govibekill.Result, checks []govibekill.Check, limits map[string]string, hints bool, seen *seenHints, inRun func(check, file string) bool, all bool) bool {
	counts := map[string]int{}
	var errs, hinted []govibekill.Finding
	for _, f := range r.Findings {
		counts[f.Check]++
		switch {
		case limits[f.Check] == "error":
			errs = append(errs, f)
		case hints:
			hinted = append(hinted, f)
		}
	}
	repeated := 0
	if seen != nil {
		fresh, err := seen.update(hinted, inRun)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if !all {
			repeated = len(hinted) - len(fresh)
			hinted = fresh
		}
	}

	for _, f := range errs {
		fmt.Printf("%s: error: %s (%s)\n", f.Pos, f.Msg, f.Check)
	}
	if len(hinted) > 0 {
		if len(errs) > 0 {
			fmt.Println()
		}
		fmt.Println("Hints may be false positives. Judge each one and change the code only where it makes the code better.")
		for _, f := range hinted {
			fmt.Printf("%s: hint: %s (%s)\n", f.Pos, f.Msg, f.Check)
		}
	}
	if repeated > 0 {
		fmt.Printf("%d %s shown by earlier runs not repeated; -all shows them.\n", repeated, plural(repeated, "hint"))
	}

	checked := fmt.Sprintf("Checked %d %s, not counting tests", r.Funcs, plural(r.Funcs, "function"))
	if seen != nil {
		checked = fmt.Sprintf("Checked %d changed %s, not counting tests", r.Funcs, plural(r.Funcs, "function"))
	}
	if len(counts) == 0 {
		fmt.Println(checked + ": no findings.")
		return true
	}
	fmt.Printf("\n%s.\n", checked)
	fmt.Printf("  %-22s %8s  %s\n", "check", "findings", "setting")
	for _, c := range checks {
		if counts[c.Name] == 0 {
			continue
		}
		result := ""
		if limits[c.Name] == "error" {
			result = "  FAILED"
		}
		line := fmt.Sprintf("  %-22s %8d  %-7s%s", c.Name, counts[c.Name], limits[c.Name], result)
		fmt.Println(strings.TrimRight(line, " "))
	}
	return len(errs) == 0
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}
