// Package patterns reports each instance of code patterns that agents tend to
// overuse. Single instances are often fine, so the patterns are meant to be
// judged by their rate per 100 functions.
package patterns

import "github.com/tsaarni/govibekill"

// Checks returns the pattern checks. Each reports every instance it finds.
func Checks() []govibekill.Check {
	return []govibekill.Check{
		{Name: "getter", Run: getter},
		{Name: "pass-through", Run: passThrough},
		{Name: "single-use-func", Run: singleUseFunc},
		{Name: "single-use-const", Run: singleUseConst},
		{Name: "one-impl-interface", Run: oneImplInterface},
		{Name: "empty-struct-methods", Run: emptyStructMethods},
		{Name: "bool-param", Run: boolParam},
		{Name: "many-params", Run: manyParams},
		{Name: "literal-constructor", Run: literalConstructor},
		{Name: "util-package", Run: utilPackage},
		{Name: "log-and-return", Run: logAndReturn},
		{Name: "failed-to", Run: failedTo},
		{Name: "blank-err", Run: blankErr},
		{Name: "nolint", Run: nolint},
		{Name: "skip-test", Run: skipTest},
		{Name: "recover", Run: recoverCall},
	}
}
