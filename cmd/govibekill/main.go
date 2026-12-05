// Govibekill checks Go code for comments that are missing, too long or only
// repeat the code, and for code patterns that agents overuse.
//
// Usage:
//
//	govibekill [flags] [dir...]
//
// Each dir, by default ".", is walked recursively. Checks are set in a YAML
// file; -defaults prints the defaults. The exit code is 1 if a check fails,
// 2 on errors.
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
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/tsaarni/govibekill"
	"github.com/tsaarni/govibekill/comments"
	"github.com/tsaarni/govibekill/patterns"
	"github.com/tsaarni/govibekill/reuse"
)

//go:embed default.yaml
var defaultConfig []byte

type config struct {
	Checks   map[string]string `yaml:"checks"`   // error, hint, off or a rate
	Settings comments.Config   `yaml:"settings"` // by check name
}

func main() {
	configPath := flag.String("config", "", "YAML file with checks and settings (default .govibekill.yaml if it exists)")
	defaults := flag.Bool("defaults", false, "print the default configuration and exit")
	disable := flag.String("disable", "", "comma-separated checks to skip")
	verbose := flag.Bool("v", false, "also list hints without -diff")
	diff := flag.String("diff", "", "check only lines changed since the merge base of this git revision and HEAD, such as main")
	flag.Parse()
	if *defaults {
		os.Stdout.Write(defaultConfig)
		return
	}

	cfg, err := load(*configPath)
	if err != nil {
		fail(err)
	}
	for _, name := range strings.Split(*disable, ",") {
		if name = strings.TrimSpace(name); name != "" {
			cfg.Checks[name] = "off"
		}
	}
	checks, err := enabled(slices.Concat(comments.Checks(cfg.Settings), patterns.Checks(), reuse.Checks()), cfg.Checks)
	if err != nil {
		fail(err)
	}
	r, err := govibekill.Run(roots(flag.Args()), checks)
	if err != nil {
		fail(err)
	}
	if *diff != "" {
		changed, err := govibekill.ChangedSince(*diff)
		if err != nil {
			fail(err)
		}
		r.Filter(changed.Has)
	}
	if !report(r, checks, cfg.Checks, *verbose, *diff != "") {
		os.Exit(1)
	}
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
// value is an error, so that a typo does not go unnoticed.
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
		if _, err := strconv.ParseFloat(limit, 64); err != nil && limit != "error" && limit != "hint" && limit != "off" {
			return nil, fmt.Errorf("check %s: %q is not error, hint, off or a rate", name, limit)
		}
	}
	return out, nil
}

// report prints the findings of failing checks, other findings as hints
// with verbose or diff, and a summary. It reports whether all checks pass.
// With diff, rate limits only give hints.
func report(r *govibekill.Result, checks []govibekill.Check, limits map[string]string, verbose, diff bool) bool {
	counts := map[string]int{}
	for _, f := range r.Findings {
		counts[f.Check]++
	}
	over := map[string]bool{}
	for _, c := range checks {
		rate, err := strconv.ParseFloat(limits[c.Name], 64)
		if counts[c.Name] > 0 && (limits[c.Name] == "error" || err == nil && !diff && r.Rate(c.Name) > rate) {
			over[c.Name] = true
		}
	}
	hints := verbose || diff
	var errs, hinted []govibekill.Finding
	for _, f := range r.Findings {
		switch {
		case over[f.Check]:
			errs = append(errs, f)
		case hints:
			hinted = append(hinted, f)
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

	what := "functions"
	if r.Funcs == 1 {
		what = "function"
	}
	if diff {
		what = "changed " + what
	}
	checked := fmt.Sprintf("Checked %d %s, not counting tests", r.Funcs, what)
	if len(counts) == 0 {
		fmt.Println(checked + ": no findings.")
		return true
	}
	fmt.Printf("\n%s.\n", checked)
	fmt.Printf("  %-22s %8s  %17s  %s\n", "check", "findings", "per 100 functions", "setting")
	for _, c := range checks {
		if counts[c.Name] == 0 {
			continue
		}
		setting := limits[c.Name]
		if _, err := strconv.ParseFloat(setting, 64); err == nil {
			setting = "max " + setting
			if diff {
				setting += ", hint with -diff"
			}
		}
		result := ""
		if over[c.Name] {
			result = "  FAILED"
		}
		line := fmt.Sprintf("  %-22s %8d  %17.1f  %-8s%s", c.Name, counts[c.Name], r.Rate(c.Name), setting, result)
		fmt.Println(strings.TrimRight(line, " "))
	}
	return len(over) == 0
}
