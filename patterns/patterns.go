// Package patterns reports code patterns that agents tend to overuse. Some are
// fine at times, so the command gives them as hints. Checks of declarations
// report at the name, so that with -diff they fire only for declarations that
// were added or whose signature changed, not for edits to old ones.
package patterns

import "github.com/tsaarni/govibekill"

// Checks returns the pattern checks. Each reports every instance it finds.
func Checks() []govibekill.Check {
	return []govibekill.Check{
		{Name: "getter", Doc: "method named GetX that only returns a field", Run: getter},
		{Name: "pass-through", Doc: "function that only calls another with the same arguments", Run: passThrough},
		{Name: "single-use-func", Doc: "short unexported function called from one place only, which could be inlined", Run: singleUseFunc},
		{Name: "one-impl-interface", Doc: "interface with one implementation in its package", Run: oneImplInterface},
		{Name: "empty-struct-methods", Doc: "empty struct with methods, used as a namespace", Run: emptyStructMethods},
		{Name: "literal-constructor", Doc: "unexported newX function that only returns a struct literal", Run: literalConstructor},
		{Name: "util-package", Doc: "package named util, helper, common, misc or similar", Run: utilPackage},
		{Name: "log-and-return", Doc: "error is logged and also returned, so it gets reported twice", Run: logAndReturn},
		{Name: "failed-to", Doc: "error message wrapped as \"failed to ...\", which piles up when wrapped", Run: failedTo},
		{Name: "blank-err", Doc: "error assigned to _ and ignored", Run: blankErr},
		{Name: "nolint", Doc: "linter silenced with //nolint", Run: nolint},
		{Name: "skip-test", Doc: "test skipped with t.Skip", Run: skipTest},
		{Name: "recover", Doc: "panic swallowed with recover", Run: recoverCall},
	}
}
