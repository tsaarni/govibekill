// Govibekill checks Go code for comments that are missing, too long or only
// repeat the code, and for code patterns that agents overuse.
//
// Usage:
//
//	govibekill [flags] [dir...]
//
// Each dir, by default ".", is walked recursively. Limits are set in a YAML
// file, see default.yaml. With -diff, findings that do not fail are printed
// as hints. The exit code is 1 if a check is over its limit, 2 on errors.
package main

import (
	"cmp"
	_ "embed"
	"errors"
	"flag"
	"fmt"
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
	Checks   map[string]string `yaml:"checks"`
	Comments comments.Config   `yaml:"comments"`
}

func main() {
	configPath := flag.String("config", "", "YAML file with limits (default .govibekill.yaml if it exists)")
	disable := flag.String("disable", "", "comma-separated checks to skip")
	verbose := flag.Bool("v", false, "also list hints without -diff")
	diff := flag.String("diff", "", "check only lines changed since the merge base of this git revision and HEAD, such as main")
	flag.Parse()

	cfg, err := load(*configPath)
	if err != nil {
		fail(err)
	}
	for _, name := range strings.Split(*disable, ",") {
		if name = strings.TrimSpace(name); name != "" {
			cfg.Checks[name] = "off"
		}
	}
	checks, err := enabled(slices.Concat(comments.Checks(cfg.Comments), patterns.Checks(), reuse.Checks()), cfg.Checks)
	if err != nil {
		fail(err)
	}
	r, err := govibekill.Run(roots(flag.Args()), checks)
	if err != nil {
		fail(err)
	}
	what := "Functions outside tests"
	if *diff != "" {
		changed, err := govibekill.ChangedSince(*diff)
		if err != nil {
			fail(err)
		}
		r.Filter(changed.Has)
		what = "Changed functions outside tests"
	}
	if !report(r, checks, cfg.Checks, *verbose || *diff != "", what) {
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
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return cfg, nil
}

// enabled returns the checks whose limit is not off. An unknown check name or
// limit is an error, so that a typo does not go unnoticed.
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
		if _, err := strconv.ParseFloat(limit, 64); err != nil && limit != "count" && limit != "off" {
			return nil, fmt.Errorf("check %s: limit %q is not a number, count or off", name, limit)
		}
	}
	return out, nil
}

// report prints the findings of checks over their limit, other findings as
// hints if hints is set, and a summary. It reports whether all checks pass.
func report(r *govibekill.Result, checks []govibekill.Check, limits map[string]string, hints bool, what string) bool {
	counts := map[string]int{}
	for _, f := range r.Findings {
		counts[f.Check]++
	}
	over := map[string]bool{}
	for _, c := range checks {
		if limit, err := strconv.ParseFloat(limits[c.Name], 64); err == nil && counts[c.Name] > 0 && r.Rate(c.Name) > limit {
			over[c.Name] = true
		}
	}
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

	fmt.Printf("\n%s: %d\n", what, r.Funcs)
	for _, c := range checks {
		if counts[c.Name] == 0 {
			continue
		}
		status := ""
		if over[c.Name] {
			status = "  over limit"
		}
		fmt.Printf("  %-22s %4d  %5.1f per 100  limit %s%s\n", c.Name, counts[c.Name], r.Rate(c.Name), limits[c.Name], status)
	}
	return len(over) == 0
}
