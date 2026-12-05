package main

import (
	"slices"
	"testing"

	"github.com/tsaarni/govibekill/comments"
	"github.com/tsaarni/govibekill/patterns"
	"github.com/tsaarni/govibekill/reuse"
)

// TestDefaults checks that default.yaml, which -defaults prints, lists every
// check and agrees with comments.Default for library users.
func TestDefaults(t *testing.T) {
	cfg, err := load("")
	if err != nil {
		t.Fatal(err)
	}
	all := slices.Concat(comments.Checks(cfg.Settings), patterns.Checks(), reuse.Checks())
	if _, err := enabled(all, cfg.Checks); err != nil {
		t.Fatal(err)
	}
	for _, c := range all {
		if cfg.Checks[c.Name] == "" {
			t.Errorf("default.yaml does not list check %s", c.Name)
		}
	}
	if cfg.Settings != comments.Default() {
		t.Errorf("default.yaml settings are %+v, comments.Default is %+v", cfg.Settings, comments.Default())
	}
}
