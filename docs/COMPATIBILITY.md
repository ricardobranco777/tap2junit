# Compatibility, gaps and limitations

This is the one place where everything that is only partly supported, not supported, or
lost in the conversion is written down. If you find a gap that isn't listed here, that's a
bug in this document: please report it.

Contents:

1. [TAP support](#1-tap-support)
2. [JUnit output](#2-junit-output)
3. [Information lost in conversion](#3-information-lost-in-conversion)
4. [Differences from nodejs/tap2junit](#4-differences-from-nodejstap2junit)
5. [nodejs/tap2junit bugs that don't happen here](#5-nodejstap2junit-bugs-that-dont-happen-here)
6. [Problems the parser reports](#6-problems-the-parser-reports)
7. [Out of scope](#7-out-of-scope)

## 1. TAP support

The parser never fails because of malformed TAP. Anything it can't understand is kept as
*extra output* (written to `<system-out>`), and anything that looks wrong is recorded as a
*problem* (see [section 6](#6-problems-the-parser-reports)). The only errors are read
errors.

Status is **Supported**, **Partial** or **Not supported**.

| Feature | Status | Notes |
|---|---|---|
| Version line `TAP version 13` / `14` | Supported | Case-sensitive. No version line means TAP 12. |
| Unknown version (`TAP version 12` written out, `15`, `abc`) | Partial | Parsed as usual, and recorded as a problem (`unrecognised TAP version %q`). |
| Version line inside a subtest | Partial | Ignored, and recorded as a problem. |
| Plan `1..N` at the start | Supported | |
| Plan at the end | Supported | Comments after a trailing plan (for example the `# tests 5` summary of `node --test`) belong to the suite, not to the last test. |
| Plan `1..0 # SKIP reason` | Supported | The suite gets one skipped testcase named after the suite. `1..0` without `SKIP` is treated the same. |
| Plan that doesn't start at 1 (`5..9`) | Partial | Recorded as a problem, and the plan is taken to mean "end value" tests, so `5..6` with two tests also gives a `plan` error (`planned 6 tests, ran 2`). |
| More than one plan | Partial | The first one is used; recorded as a problem. |
| Plan that doesn't match the number of tests | Supported | Reported as an error testcase named `plan`. Missing tests are **not** invented (see section 4). |
| No plan | Supported | Reported as an error testcase named `plan`. |
| Test point `ok` / `not ok` | Supported | Lower case only: `OK 1` is an unknown line. `not  ok` (several spaces) is accepted. |
| Test number | Supported | Optional. A missing number is `last+1`. A number that isn't `last+1` is recorded as a problem; it isn't a failure. Numbers are checked separately at each nesting level. |
| Description | Supported | The `-` separator is optional. `\#` and `\\` are unescaped. Leading and trailing whitespace is trimmed. An empty description is valid. |
| `# SKIP` and `# TODO` directives | Supported | Case-insensitive, and matched as a *prefix of the word*: `skipped`, `Todo:` and `SKIPPING` all count and `# todolist` is a TODO. The rest of that word, a `:` and the whitespace after it are dropped, so `# SKIPPING it` has the reason `it`. `\#` and `\\` are unescaped in the reason. |
| Text after `#` that isn't a directive | Supported | `ok 1 foo # some note`: the note becomes a comment of that test (`<system-out>`). It isn't part of the name. |
| `Bail out!` | Supported | Case-insensitive. Stops the stream; the lines after it are kept as extra output. A `TAP version` line at the stream's indentation after a bail out still starts a new stream. A bail out inside a subtest stops everything. |
| YAML diagnostic blocks (`---` ... `...`) | Partial | See below. |
| Subtests | Supported | See the three header placements below. |
| Pragmas (`pragma +name`, `pragma -name`) | Partial | **Recorded but not enforced**: `pragma +strict` has no effect, and pragmas don't appear in the XML. A malformed `pragma` line is an unknown line. |
| Comments (`# ...`) | Supported | Attached to the previous test point, or to the suite if there isn't one or the plan was already seen at the end. |
| Unknown lines | Supported | Kept in order as extra output, in `<system-out>`. They never cause an error. |
| Concatenated streams | Supported | A `TAP version` line at the stream's indentation, after the first TAP line, starts a new stream. Each stream has its own numbering and plan. All streams of one input share one `<testsuite>`. |
| TAP 12 input that contains YAML | Partial | The block is decoded, and a problem is recorded (`YAML block in a stream with no TAP version line`) once per stream. |
| Windows line endings | Supported | A trailing `\r` is removed. A lone `\r` is not a line separator. |
| UTF-8 byte order mark | Supported | Removed from the start of the input. |
| Very long lines | Supported | There is no line length limit. |
| Indentation | Supported | A tab counts as 4 columns. Indentation is measured from leading whitespace only, so trailing whitespace can't change it. |

### YAML blocks

- A block starts with a `---` line, indented deeper than the test point right before it,
  and ends with a `...` line at **exactly the same indentation** as the `---`.
- **Everything inside a block is YAML content**, even if it looks like TAP: a `TAP version
  13`, `ok 1`, `1..4` or `Bail out!` line in a stack trace is not parsed as TAP.
- **Recovery:** if a non-empty line indented *less* than the `---` shows up before the
  `...`, the block is considered not closed (a problem is recorded), it ends just before
  that line, and that line is parsed as normal TAP.
- The block is always kept as text (`YAMLRaw`, with its indentation removed). It's also
  decoded into a map, but only if it is a YAML mapping, is valid YAML, and has **at most
  5000 lines**. Longer blocks aren't decoded because the YAML library checks for duplicate
  keys in quadratic time. When a block isn't decoded, the values that come from it (message,
  severity, duration, exit code) are unavailable and the defaults are used; the text still
  goes into the failure body.
- Raw control characters (for example an ANSI escape inside a YAML scalar) make a block
  invalid YAML, so it isn't decoded either.
- A `---` that doesn't come directly after a test point isn't a YAML block.

### Subtest headers

A subtest is an indented stream, followed by a test point at the parent's indentation that
closes it. The `# Subtest: name` header is recognised in all the placements seen in the
wild:

| Placement | Example producer | Supported |
|---|---|---|
| At the child's indentation | node-tap, TAP 14 spec examples | Yes |
| At the parent's indentation, before the indented lines | `node --test` | Yes |
| No header, just an indented stream | older node-tap | Yes |

`node --test` also writes a `# Subtest: X` header before every test that has no
children. Such a header only names that test; it doesn't create an empty subtest and isn't
stored as a comment.

The name of a subtest is its header, or the description of the test point that closes it.
A subtest that is never closed (the input ends, or the output was cut off) is attached to a
made-up failing test point and a problem is recorded.

## 2. JUnit output

The XML is validated, in the tests, against Jenkins' `junit-10.xsd` (a copy is in
`testdata/schema/`) with `xmllint`. It is read by Jenkins, GitLab, GitHub Actions reporters,
Azure DevOps and CircleCI.

### What is written

| Element | Attributes and content |
|---|---|
| `<testsuites>` | `tests`, `failures`, `errors`, `time`. There is no `skipped` attribute (the schema doesn't allow one here), and no `name`. |
| `<testsuite>` | `name`, `tests`, `failures`, `errors`, `skipped`, `time`; `timestamp` and `hostname` only with `-timestamp`; `package` only with `-package`. Contains testcases, then `<system-out>` and `<system-err>` if they have content. |
| `<testcase>` | `name`, `classname`, `time` (always written; `0.000000` if unknown). Contains one of `<skipped>`, `<failure>`, `<error>` or nothing, then `<system-out>` and `<system-err>` if they have content. |
| `<failure>`, `<error>`, `<skipped>` | `message` and `type` (when not empty). `<failure>` and `<error>` have the full YAML block as their text. A failing test without a YAML block has the comments that follow it as their text instead (see section 4). |

Times: `<testsuite>` and `<testsuites>` have 3 decimals (that's the schema's limit),
`<testcase>` has 6. The sum of the testcase times is computed from the unrounded values and
rounded once at the end, so the output is the same on every platform.

With `-root testsuite`, a single `<testsuite>` is the root element instead.

### Allowed by the Jenkins schema but never written

| Item | Why |
|---|---|
| `<properties>` / `<property>` | TAP has nothing to put there, and the command never fills them in. (The Go types support them.) |
| `file`, `line`, `id`, `group`, `flakes`, `log`, `url`, `version` | TAP has no such information. |
| `<rerunFailure>`, `<rerunError>`, `<flakyFailure>`, `<flakyError>` | Maven Surefire extensions; TAP has no equivalent. |
| Nested `<testsuite>` inside `<testsuite>` | `-subtests suites` writes a flat list of suites, named with the full path. |
| `disabled` | Not a standard attribute. |

### Stricter schemas

Only Jenkins' schema is checked. Validators based on the older Ant-derived JUnit schema may
reject this output, because we write `<skipped>`, put `<system-out>` and `<system-err>`
inside `<testcase>`, and leave out `timestamp` and `hostname` unless asked.

## 3. Information lost in conversion

TAP data that doesn't appear in the XML, or appears only in an altered form:

| What | What happens |
|---|---|
| The test point that closes a subtest (with `-subtests flatten`, the default) | Not a testcase of its own, so that nothing is counted twice. Its duration and YAML are dropped. It is kept (as a testcase) when the subtest has no testcases, or when it failed but none of its tests did. |
| YAML of passing and skipped tests | Dropped, except `duration_ms`, which becomes the testcase time. (The YAML of failing tests is kept whole, in the body.) |
| The YAML values `exitcode` and `severity` | Used to choose between `<error>` and `<failure>` and for `type`; they stay in the body for failing tests only. |
| Plan reasons other than `SKIP` (`1..4 # why`) | Dropped. |
| Pragmas | Dropped. |
| The TAP version | Dropped. A version problem goes to `<system-err>`. |
| Test numbers | Only in testcase names (`3 - description`). With `-classname-from-path`, a path-like description loses its number. |
| The text of a `# Subtest:` header, when it differs from the closing test point's description | With `flatten`, the header is used in the classname and the closing description is dropped. |
| The order between suite comments and unknown lines | `<system-out>` of a suite has all comments first, then all unknown lines, each group in order. |
| Comment markup | The `#` and one space after it are removed. |
| Lines after a `Bail out!` | Kept only as text in `<system-out>`; they are not parsed. |
| `Bail out!` itself | One error testcase named `Bail out!`. Tests that were planned but never ran are not reported (see section 4). |
| Timestamps | TAP has none. `timestamp` is the conversion time, and only with `-timestamp`. |
| Characters XML can't hold | Control characters (except tab, newline and carriage return), U+FFFE and U+FFFF, and each invalid UTF-8 byte, become U+FFFD. ANSI escape sequences are removed. This applies to every string in the output. |
| YAML that can't be decoded (invalid, not a mapping, over 5000 lines, with control characters) | The raw text is kept in the failure body, but `message`, `severity`, `failureType`, `exitcode` and `duration_ms` aren't available. |
| Problems found in subtests with `flatten` | In the suite's `<system-err>` as `line N: message`, without the name of the subtest. |
| Everything the converter doesn't read from the YAML (`code`, `stack`, `data`, ...) | Only in the failure body, as text. |

## 4. Differences from nodejs/tap2junit

[nodejs/tap2junit](https://github.com/nodejs/tap2junit) is the Python tool used by Node.js
CI. This tool accepts its command line, `tap2junit -i in.tap -o out.xml [-c] [-n NAME]
[-p PKG]` (and the `--input`, `--output`, `--compact`, `--name`, `--package` forms), but the
output is deliberately different in these ways. The "nodejs" examples are taken from the
expected outputs in that project's `test/output/` directory, at commit `0601e2d`.

**`-i` and `-o` are optional.** Without `-i` the input is standard input; without `-o` the
XML goes to standard output. Several inputs can be given, as `-i` (repeated) or as
positional arguments.

**The parser never aborts.** nodejs/tap2junit raises an error for a missing plan, test
numbers that go down, a version below 13, and YAML without a version line. Here those
are reported inside the XML (an error testcase named `plan`, or a line in `<system-err>`)
and the conversion goes on.

**Missing tests aren't invented.** For `test-bailout.tap` (plan `1..5`, bail out after test 3):

```
TAP version 13
1..5
ok 1 /MyTest/1
ok 2 /MyTest/2
# My test 2 comments
ok 3 /MyTest/3
Bail out! Fatal condition met which prevent to continue
```

nodejs/tap2junit writes 5 testcases, and makes up the failing ones:

```xml
<testcase name="Bail out for Test 4">
    <failure type="failure" message=" (0)"/>
    <system-err>Fatal condition met which prevent to continue</system-err>
</testcase>
<testcase name="Test 5 missing">
    <error type="-1" message="missing (-1)"> ... </error>
</testcase>
```

This tool writes the 3 tests that ran and one error testcase for the bail out:

```xml
<testcase name="Bail out!" classname="test-bailout" time="0.000000">
  <error message="Fatal condition met which prevent to continue" type="bailout"></error>
</testcase>
```

With a plan that doesn't match (`1..5` but 3 tests and no bail out), there's one error
testcase named `plan` with the message `planned 5 tests, ran 3`, instead of one failing
testcase per missing test.

**Testcase names keep the number and have no `- ` prefix.** For `ok 1 - top level 1`,
nodejs/tap2junit writes `name="- top level 1"` (the dash comes from the `node --test`
format); this tool writes `name="1 - top level 1"`. The number keeps names unique when
descriptions repeat.

**Path-like descriptions are split only on request.** nodejs/tap2junit turns
`ok 1 /MyTest/1` into `name="1" classname="MyTest"`, and `a.b.c` into class `a.b` and name
`c`. This tool uses the whole description as the name and the suite name as the classname,
unless `-classname-from-path` is given; then only `/` splits (`/My/Test/1.5 parses` gives
classname `My.Test`, name `1.5 parses`: the slashes become dots and the test number is
dropped), so `a.b.c` and `parses 1.5 correctly` are left alone. (Splitting on `.` is what
produced classnames like `- .usr.home...` upstream.)

**A TODO test that passes is a pass.** For `ok 3 - frobnicate # TODO not ready`,
nodejs/tap2junit writes `<skipped type="skipped" message="..."/>`. This tool writes a passing
testcase with `<system-out>TODO passed unexpectedly: not ready</system-out>`. (In
`test.tap` from Node.js CI that's 7 tests: nodejs/tap2junit reports 45 skipped tests, this
tool 38.)

**A failing test with a directive is skipped.** nodejs/tap2junit only looks at the directive of
`ok` lines, so `not ok # TODO` and `not ok # SKIP` are failures there. Here both are skipped,
as the TAP specification says. Use `-todo-failure` to make a failing TODO a failure.

**Subtests: the closing test point is dropped.** For `test-nested.tap` (5 tests in two
nested levels, `parent` and `nested`; one test fails) nodejs/tap2junit writes 7 testcases and
2 failures, because the closing test points `nested` and `parent` are counted as well as the
tests inside. This tool writes 5 testcases and 1 failure, with `classname="test-nested /
parent / nested"` for the nested tests. `-subtests suites` gives every subtest its own
`<testsuite>` instead.

**TAP inside a YAML block isn't parsed as tests.** `yaml-block.tap` is one failing test
whose `stack:` contains a whole `node --test` run. nodejs/tap2junit writes 65 testcases
for it; this tool writes 1, with the embedded text in the failure body.

**Comments are text, not a Python list.** nodejs/tap2junit writes
`<system-err>['# Subtest: top level 4']</system-err>`. Here comments are joined with
newlines and have the `# ` removed.

**The comments of a failing test are the failure body.** JUnit viewers show the text of
`<failure>` as the details of a failure, and some of them (openQA, for example) show nothing
else. Plain TAP has no YAML block, so the comments after a `not ok` line, like a traceback,
are written as the text of `<failure>` and are not repeated in `<system-err>`. With a YAML
block, the block is the text and the comments are in `<system-err>`. Comments of passing and
skipped tests are in `<system-out>`, as before. nodejs/tap2junit writes the comments of a
failing test to `<system-err>` only.

**Only `crashed` tests are errors, and the type is explicit.** As in nodejs/tap2junit, a
negative `exitcode` or `severity: crashed` gives `<error>`. Here the `type` is `crashed`;
nodejs/tap2junit used the exit code. For a failure, `message` falls back from the YAML
`message`, then `error`, then the description, then `failed`; nodejs/tap2junit writes
`severity (exitcode)`, for example ` (0)`.

**`hostname` only with `-timestamp`.** nodejs/tap2junit always writes it. The `disabled`
attribute (which comes from its Python library) isn't written.

**Suite times have 3 decimals, test times 6.** nodejs/tap2junit writes whatever floating
point number comes out of its arithmetic, for example `1.1381459999999999` (`test3.xml`).

**The default suite name is the base name.** nodejs/tap2junit uses the input path as given
without its extension (`os.path.splitext(in_file.name)[0]`), so `dir/test.tap` gives a suite
called `dir/test`. This tool uses only the base name, `test`. A path in a suite name depends
on where the tool was run from. Two inputs with the same base name in different directories
get the same suite name; use `-name` (single input) or rename the files if that matters.

**More input is accepted.** TAP 14 and its subtests, pragmas, `Bail out!` in any case,
concatenated streams even after a bail out, escapes in directives, non-UTF-8 input.

## 5. nodejs/tap2junit bugs that don't happen here

From its open and closed issues and pull requests (checked on 2026-12-17). Each has a
regression fixture in `testdata/` with the expected output in `*.xml`, and the assertions
are in `regress_test.go`.

| Upstream | Bug | Fixture |
|---|---|---|
| issue #50 | "Descending test id" abort on nested `node --test` output | `regress_nested_numbering` |
| issue #64 | Names and classnames with trailing spaces; comments written as a Python list | `regress_trailing_space` |
| issue #65 | `- ` and a leading `/` in the classname | `regress_classname_path` |
| issue #62 | Suite times that differ between platforms | all fixtures (fixed formats), and the unit tests in `junit/` |
| issue #3 | Strict assumptions about YAML content | `regress_yaml_types` |
| PR #66 | Wrong indentation with trailing whitespace; phantom failing tests when there is no final newline | `regress_trailing_ws` |
| issue #48 | Phantom testcases from TAP-looking lines inside a YAML stack | `regress_tap_in_yaml` |
| PR #54 | `stack` missing from the failure | `regress_tap_in_yaml`, `node_ci` |
| issue #28, PR #45 | Crash on non-ASCII output under a non-UTF-8 locale | `regress_utf8` |
| issue #2 | A plan at the end wasn't recognised | `node_test`, `upstream/test-plan-at-end` |

## 6. Problems the parser reports

A *problem* is something wrong with the TAP that the parser worked around. Problems aren't
failures. Each has a line number and shows up in the suite's `<system-err>` as
`line N: message`, except the two plan problems of a whole stream, which are reported as a
testcase named `plan` instead (and, with `-subtests suites`, also for each subtest). The
plan problems of a subtest, with the default `flatten`, go to `<system-err>`.

| Message | Cause | Where it shows up |
|---|---|---|
| `no plan` | The stream has no `1..N` line (and didn't bail out). | Error testcase `plan` |
| `planned %d tests, ran %d` | The plan and the number of tests disagree (and the stream didn't bail out). | Error testcase `plan` |
| `more than one plan` | A second `1..N` line. The first is used. | `<system-err>` |
| `plan starts at %d, not 1` | A plan like `5..9`. | `<system-err>` |
| `test number %d out of order, expected %d` | A number that isn't the previous one plus one, at its nesting level. | `<system-err>` |
| `unrecognised TAP version %q` | A version line that isn't 13 or 14. | `<system-err>` |
| `TAP version line inside a subtest` | An indented version line. It's ignored. | `<system-err>` |
| `YAML block in a stream with no TAP version line` | TAP 12 with a diagnostic block. Reported once per stream. | `<system-err>` |
| `YAML block not closed` | The input ended, or a less-indented line came, before the `...`. | `<system-err>` |
| `subtest has no closing test point` | An indented stream with no test point at the parent's level after it. | `<system-err>` |

## 7. Out of scope

| Not built | Why |
|---|---|
| Validation against the original Ant JUnit schema | It requires attributes and forbids elements that the Jenkins schema allows; Jenkins' is the common denominator. |
| Maven Surefire extensions (`flakyFailure`, `rerunFailure`, ...) | TAP has nothing that maps to them. |
| JUnit's newer Open Test Reporting format | A different XML format that few tools read yet. |
| Inventing testcases for missing tests | See section 4: one `plan` error says it all. |
| JUnit to TAP conversion | Only one direction is useful for CI. |
| Watch mode and streaming output | JUnit needs the totals first, so the whole report is built in memory. |
| Configuration files | Every option is a flag. |
| Coloured terminal output | The tool only writes XML, and removes colour from the input. |
| Network access | Nothing is ever downloaded or sent. |
| Distribution packages (Homebrew, deb/rpm, AUR), container images, signed releases | Could come later. |
| Enforcing pragmas | They're recorded only (section 1). |
| Splitting classnames on `.` | It mangles ordinary descriptions; only `/` is supported, with `-classname-from-path`. |
