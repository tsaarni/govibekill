# govibekill

govibekill checks Go code written by coding agents. It finds code that is overcommented, comments that are missing, too long or only repeat the code, silenced linters and skipped tests, code that repeats a function the repository already has, and names exported without need.

Run it on what changed since the last commit, such as after each turn of a coding agent:

```
go run github.com/tsaarni/govibekill/cmd/govibekill@latest -diff HEAD ./...
```

```
net/flow.go:9:1: error: comment has 35 words, max 30 (comment-length)

Hints may be false positives. Judge each one and change the code only where it makes the code better.
net/flow.go:12:6: hint: Flow looks like addrPort at net/addr.go:9 (0.72, both call .Unmap, netip.AddrFromSlice, netip.AddrPortFrom): reuse it if it does the same (similar-func)
net/flow.go:21:38: hint: linter is silenced: //nolint:gosec (nolint)
2 hints shown by earlier runs not repeated; -all shows them.
```

Errors make the exit code 1. Hints never fail; they point at something worth a look. Each hint is shown once; `-all` shows them again. Use `-diff main` to check the whole branch. Without `-diff` the whole tree is checked and hints are hidden.

Each check is `error`, `hint` or `off`, set in `.govibekill.yaml`. `govibekill -checks` lists every check with a description, and `govibekill -defaults` prints every setting; they are also in [default.yaml](cmd/govibekill/default.yaml). To skip a check, use `-disable name`.

The checks are also a Go library: a check is a function that gets the parsed files and reports findings. See `comments`, `patterns` and `reuse` for examples.
