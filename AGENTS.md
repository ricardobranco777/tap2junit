# AGENTS.md

Guidance for AI coding agents working in this repository.

## What this is

A Go library and command line tool that converts TAP (versions 12, 13 and 14) to JUnit XML.
Module path: `github.com/ricardobranco777/tap2junit`. Licence: BSD 2-Clause.

## Layout

| Path | Purpose |
|---|---|
| `tap/` | TAP parser. Never fails on malformed input; records `Problem` values instead. |
| `convert/` | Turns parsed TAP documents into the JUnit model. All mapping rules live here. |
| `junit/` | JUnit XML model and writer. Output must validate against `testdata/schema/junit-10.xsd`. |
| `tap2junit.go` | Root package: `ConvertStream` ties the three together. |
| `cmd/tap2junit/` | The CLI. |
| `docs/COMPATIBILITY.md` | Every gap, difference and piece of information lost in conversion. |
| `testdata/` | TAP fixtures and golden `.xml` files. `testdata/upstream/` is Apache-2.0 material from nodejs/tap2junit; leave the `.tap` files unmodified. |

## Commands

`make help` lists the targets. The main ones:

```sh
make             # build ./tap2junit (also: make install / make uninstall, honouring PREFIX and DESTDIR)
make check        # gofmt, vet, golangci-lint, go mod tidy -diff, tests with -race and a required xmllint
make test         # go test -race ./...
make update       # rewrite golden files, then review the diff by eye
make fuzz         # FuzzParse and FuzzConvert, FUZZTIME=30s by default
make vulncheck    # govulncheck
make dist         # static linux binaries and SHA256SUMS in ./dist (VERSION, PLATFORMS)
```

Fix linter findings rather than disabling linters (config is in `.golangci.yml`).
`xmllint` (libxml2-utils) is the only external program the tests use; `make check` fails if
it is missing.

## Rules

- **No attribution.** Never add `Co-Authored-By` trailers, "Generated with" lines or any
  other mention of an AI tool to commit messages, pull request descriptions, code or docs.
- **Never commit to `master`.** Work on a feature branch. Don't push, merge or open a PR
  unless asked.
- **Dependencies:** the only third-party module is `go.yaml.in/yaml/v3`. Don't add another
  without asking. Run dev tools with `go run pkg@version`; don't add them to `go.mod`.
- **No Node.js, Python, Bats or Perl** in the build, tests or CI. TAP samples are static files.
- **Every Go file** starts with `// SPDX-License-Identifier: BSD-2-Clause` and a blank line.
- **Doc comments** are required on all exported identifiers (a test enforces it).
- **ASCII punctuation** in docs and comments: use `...`, `-`, `to`, not `…`, em dashes or arrows.
- **Releases:** a release is a `vX.Y.Z` tag. Pushing it runs
  `.github/workflows/release.yml`, which runs `make dist` and publishes the linux binaries
  and `SHA256SUMS`. No GoReleaser or other release tools or third-party actions.

## Behaviour changes need docs and tests

- A change to what is parsed or emitted must update `docs/COMPATIBILITY.md` in the same
  commit. `docs_test.go` checks that every `testdata/regress_*.tap` fixture and every
  `tap.ProblemMessages` template appears in it.
- A new parser problem needs a `Msg*` constant in `tap/problems.go`, an entry in
  `ProblemMessages`, and a row in section 6 of the compatibility doc.
- A new CLI flag must appear in the README flag table (`cmd/tap2junit/docs_test.go` checks).
- Add a fixture (`testdata/name.tap` plus `name.xml`) rather than only a unit test when the
  change affects output. Variants of one fixture use `name.variant.xml`, driven by the
  tables in `tap2junit_test.go`.
- Don't hand-edit golden files. Regenerate with `-update` and read the diff.
- Bugs found in nodejs/tap2junit that we avoid get a `regress_*` fixture and an assertion
  in `regress_test.go`.

## Design notes that are easy to get wrong

- The parser is forgiving by design: no error return for bad TAP, only for read errors.
- Everything inside a YAML block is content, even if it looks like TAP. Blocks over 5000
  lines are kept raw but not decoded (the YAML library's duplicate-key check is quadratic).
- With `-subtests flatten`, the test point that closes a subtest is dropped unless the
  subtest produced no testcases, or it failed while none of its children did.
- `<testsuites>` must not get a `skipped` attribute (the schema forbids it). Suite times use
  3 decimals, testcase times 6, summed from unrounded values.
- XML text goes through `junit/wire.go` for minimal escaping and sanitising; don't marshal
  the public types directly.
- Output must be byte-for-byte stable across platforms.
- The default suite name is the base name of the input path, minus its extension, or `stdin`.

## Shell notes

Use `rm -f` rather than `rm`: it can be aliased to an interactive prompt in some environments.
