# tap2junit

[![CI](https://github.com/ricardobranco777/tap2junit/actions/workflows/ci.yml/badge.svg)](https://github.com/ricardobranco777/tap2junit/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/ricardobranco777/tap2junit.svg)](https://pkg.go.dev/github.com/ricardobranco777/tap2junit)
[![License](https://img.shields.io/badge/license-BSD--2--Clause-blue.svg)](LICENSE)

Converts [TAP](https://testanything.org/) (versions 12, 13 and 14) to JUnit XML. It is a Go
library and a command line tool. The only third-party dependency is a YAML parser.

The output is checked against the Jenkins `junit-10.xsd` schema. The parser never fails on
malformed TAP: it reports what it found wrong inside the XML.

## Install

```sh
go install github.com/ricardobranco777/tap2junit/cmd/tap2junit@latest
```

Each release has static linux binaries for amd64, arm64, ppc64le and s390x, plus a
`SHA256SUMS` file. Replace `vX.Y.Z` with a release tag:

```sh
curl -fsSL -o tap2junit https://github.com/ricardobranco777/tap2junit/releases/download/vX.Y.Z/tap2junit-linux-amd64
chmod +x tap2junit

# To verify, download the binary under its release name, next to SHA256SUMS
sha256sum -c --ignore-missing SHA256SUMS
```

## Usage

```sh
tap2junit results.tap > results.xml
tap2junit -o results.xml results.tap
some-test-command | tap2junit -n unit -o results.xml
tap2junit a.tap b.tap -o all.xml      # one <testsuite> per input
```

Flags can be written with one or two dashes, and may come before or after the files. With
no file, or with `-`, the input is standard input.

| Flag | Meaning |
|---|---|
| `-i`, `-input FILE` | Input file; may be repeated; same as a positional file. |
| `-o`, `-output PATH` | Output file (default: standard output). Written atomically. |
| `-c`, `-compact` | Don't indent the XML. |
| `-n`, `-name NAME` | Suite name (only with a single input). Default: the base name of the input without its extension, or `stdin`. |
| `-p`, `-package NAME` | Set the `package` attribute of each testsuite. |
| `-classname NAME` | Classname of the testcases. |
| `-classname-from-path` | Split path-like descriptions (`/a/b/1`) into classname and name. |
| `-subtests MODE` | `flatten` (default) or `suites`. |
| `-root ELEMENT` | `testsuites` (default) or `testsuite`. |
| `-todo-failure` | Treat failing TODO tests as failures. |
| `-timestamp` | Add `timestamp` and `hostname` to each suite. |
| `-passthrough` | Copy the input to standard error while converting. |
| `-fail` | Exit with 3 if any test failed or errored. |
| `-version` | Print the version and exit. |

Exit codes: `0` converted, `1` I/O error, `2` bad usage, `3` tests failed (with `-fail`).

## Library

```go
package main

import (
	"os"
	"strings"

	"github.com/ricardobranco777/tap2junit"
	"github.com/ricardobranco777/tap2junit/convert"
	"github.com/ricardobranco777/tap2junit/junit"
)

func main() {
	in := strings.NewReader("TAP version 13\n1..2\nok 1 - works\nnot ok 2 - breaks\n")
	opts := convert.Options{SuiteName: "demo"}
	if _, err := tap2junit.ConvertStream(in, os.Stdout, opts, junit.WriteOptions{}); err != nil {
		panic(err)
	}
}
```

The packages are `tap` (parser), `convert` (TAP to JUnit model), `junit` (XML writer) and the
root package, which ties them together. See [pkg.go.dev](https://pkg.go.dev/github.com/ricardobranco777/tap2junit).

## How TAP maps to JUnit

| TAP | JUnit |
|---|---|
| Input | One `<testsuite>` |
| `ok 1 - desc` | `<testcase name="1 - desc">` |
| `not ok` | `<failure>`; the YAML block is the body, or the comments that follow the test if there is none |
| Crashed (`exitcode < 0`, `severity: crashed`) | `<error type="crashed">` |
| `# SKIP reason` | `<skipped message="reason">` |
| `not ok # TODO reason` | `<skipped message="TODO: reason">` (a failure with `-todo-failure`) |
| `ok # TODO reason` | Passed, with a note in `<system-out>` |
| Subtest | Flattened into the classname, or its own suite with `-subtests suites` |
| `Bail out!` | Error testcase `Bail out!` |
| Missing or wrong plan | Error testcase `plan` |
| `1..0 # SKIP` | One skipped testcase |
| Comments, unknown lines | `<system-out>` (the comments of a failing test are its `<failure>` body) |
| Other parser problems | `<system-err>` |

## Migrating from nodejs/tap2junit

The options `-i -o -c -n -p` work the same way, so most command lines keep working. The
output differs in places (names, TODO handling, subtests, no aborts); see
[docs/COMPATIBILITY.md](docs/COMPATIBILITY.md#4-differences-from-nodejstap2junit).

## Limitations

Everything that is partly supported or lost in the conversion is listed in
[docs/COMPATIBILITY.md](docs/COMPATIBILITY.md).
