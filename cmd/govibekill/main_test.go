package main

import (
	"testing"

	"github.com/tsaarni/govibekill/comments"
)

// TestDefaults checks that default.yaml, which -defaults prints, lists every
// check and agrees with comments.Default for library users.
func TestDefaults(t *testing.T) {
	cfg, err := load("")
	if err != nil {
		t.Fatal(err)
	}
	all := allChecks(cfg)
	if _, err := enabled(all, cfg.Checks); err != nil {
		t.Fatal(err)
	}
	for _, c := range all {
		if cfg.Checks[c.Name] == "" {
			t.Errorf("default.yaml does not list check %s", c.Name)
		}
		if c.Doc == "" {
			t.Errorf("check %s has no Doc, which -checks lists", c.Name)
		}
	}
	if cfg.Settings != comments.Default() {
		t.Errorf("default.yaml settings are %+v, comments.Default is %+v", cfg.Settings, comments.Default())
	}
}
