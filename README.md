# govibekill

govibekill checks Go code written by coding agents. It finds code that is overcommented, comments that are missing, too long or only repeat the code, silenced linters and skipped tests, and code that repeats a function the repository already has.

Run it on what changed since `main`:

```
go run github.com/tsaarni/govibekill/cmd/govibekill@latest -diff main ./...
```

```
net/flow.go:9:1: error: comment has 35 words, max 30 (comment-length)

Hints may be false positives. Judge each one and change the code only where it makes the code better.
net/flow.go:12:1: hint: Flow looks like addrPort at net/addr.go:9 (0.72, both call .Unmap, netip.AddrFromSlice, netip.AddrPortFrom): reuse it if it does the same (similar-func)
net/flow.go:21:38: hint: linter is silenced: //nolint:gosec (nolint)
```

Errors make the exit code 1. Hints never fail; they point at something worth a look. Without `-diff` the whole tree is checked and hints are hidden, since they would repeat on every run.

Each check is `error`, `hint`, `off` or a rate limit, such as `2.5` findings per 100 functions, set in `.govibekill.yaml`. Rate limits fail only on a whole tree; under `-diff` they give hints, since a rate over a few changed functions means little. `govibekill -defaults` prints every check and setting; they are also in [default.yaml](cmd/govibekill/default.yaml). To skip a check, use `-disable name`.

The checks are also a Go library: a check is a function that gets the parsed files and reports findings. See `comments`, `patterns` and `reuse` for examples.
