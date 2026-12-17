// SPDX-License-Identifier: BSD-2-Clause

// Command tap2junit converts TAP (versions 12, 13 and 14) to JUnit XML.
//
// Run "tap2junit -h" for the flags. Exit codes: 0 converted, 1 I/O error, 2 bad usage,
// 3 failed tests (only with -fail).
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/ricardobranco777/tap2junit"
	"github.com/ricardobranco777/tap2junit/convert"
	"github.com/ricardobranco777/tap2junit/junit"
	"github.com/ricardobranco777/tap2junit/tap"
)

// version is set at build time with -ldflags "-X main.version=...". When it isn't (for
// example after "go install ...@v1.2.3"), the module version is used.
var version = "dev"

// Exit codes.
const (
	exitOK     = 0
	exitIO     = 1
	exitUsage  = 2
	exitFailed = 3
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// stringList is a flag that can be given several times.
type stringList []string

func (l *stringList) String() string { return strings.Join(*l, ",") }

func (l *stringList) Set(v string) error {
	*l = append(*l, v)
	return nil
}

// config holds the flag values.
type config struct {
	inputs            stringList
	output            string
	compact           bool
	name              string
	pkg               string
	classname         string
	classnameFromPath bool
	subtests          string
	root              string
	todoFailure       bool
	timestamp         bool
	passthrough       bool
	fail              bool
	showVersion       bool
}

// newFlagSet registers every flag. Short and long names are registered on the same
// variable.
func newFlagSet() (*flag.FlagSet, *config) {
	fs := flag.NewFlagSet("tap2junit", flag.ContinueOnError)
	c := &config{}
	str := func(p *string, def string, names ...string) {
		for _, n := range names {
			fs.StringVar(p, n, def, "")
		}
	}
	boolean := func(p *bool, names ...string) {
		for _, n := range names {
			fs.BoolVar(p, n, false, "")
		}
	}
	for _, n := range []string{"i", "input"} {
		fs.Var(&c.inputs, n, "")
	}
	str(&c.output, "", "o", "output")
	boolean(&c.compact, "c", "compact")
	str(&c.name, "", "n", "name")
	str(&c.pkg, "", "p", "package")
	str(&c.classname, "", "classname")
	boolean(&c.classnameFromPath, "classname-from-path")
	str(&c.subtests, "flatten", "subtests")
	str(&c.root, "testsuites", "root")
	boolean(&c.todoFailure, "todo-failure")
	boolean(&c.timestamp, "timestamp")
	boolean(&c.passthrough, "passthrough")
	boolean(&c.fail, "fail")
	boolean(&c.showVersion, "version")
	return fs, c
}

const usageText = `Usage: tap2junit [flags] [FILE ...]

Converts TAP (versions 12, 13 and 14) to JUnit XML. With no FILE, or with "-", it reads
standard input. The XML goes to standard output unless -o is given.

Flags:
  -i, -input FILE        input file; may be repeated; same as a positional FILE
  -o, -output PATH       output file (default: standard output)
  -c, -compact           don't indent the XML
  -n, -name NAME         suite name (only allowed with a single input)
  -p, -package NAME      set the testsuite "package" attribute
  -classname NAME        testcase classname
  -classname-from-path   split path-like descriptions into classname + name
  -subtests MODE         flatten|suites (default flatten)
  -root ELEMENT          testsuites|testsuite (default testsuites)
  -todo-failure          treat failing TODO tests as failures
  -timestamp             add an ISO-8601 timestamp and hostname to each suite
  -passthrough           copy the input TAP to standard error while converting
  -fail                  exit 3 if any test failed or errored
  -version               print the version and exit

Flags can be written with one or two dashes, and may come before or after the files.

Exit codes: 0 converted, 1 I/O error, 2 bad usage, 3 tests failed (with -fail).
`

func usage(w io.Writer) { _, _ = io.WriteString(w, usageText) }

// parseInterspersed parses flags that can appear anywhere between the positional
// arguments (the flag package stops at the first one). "--" ends the flags.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) < len(args) && args[len(args)-len(rest)-1] == "--" {
			return append(positional, rest...), nil
		}
		if len(rest) == 0 {
			return positional, nil
		}
		positional = append(positional, rest[0])
		args = rest[1:]
	}
}

// run is main without the process-level parts, so that it can be tested.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs, c := newFlagSet()
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	positional, err := parseInterspersed(fs, args)
	switch {
	case errors.Is(err, flag.ErrHelp):
		usage(stdout)
		return exitOK
	case err != nil:
		return usageError(stderr, err.Error())
	}
	if c.showVersion {
		_, _ = fmt.Fprintf(stdout, "tap2junit %s\n", versionString())
		return exitOK
	}

	opts, wopts, err := c.options()
	if err != nil {
		return usageError(stderr, err.Error())
	}
	inputs := append(slices.Clone(c.inputs), positional...)
	if len(inputs) == 0 {
		inputs = []string{"-"}
	}
	if c.name != "" && len(inputs) > 1 {
		return usageError(stderr, "-name can only be used with a single input")
	}
	if wopts.Root == junit.RootTestsuite && (len(inputs) > 1 || opts.Subtests == convert.Suites) {
		return usageError(stderr, "-root testsuite needs a single input and -subtests flatten, so that there is exactly one suite")
	}

	var converted []convert.Input
	for _, in := range inputs {
		docs, err := readInput(in, stdin, stderr, c.passthrough)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "tap2junit: %v\n", err)
			return exitIO
		}
		converted = append(converted, convert.Input{Name: suiteName(in), Docs: docs})
	}
	report := convert.Convert(converted, opts)

	var buf bytes.Buffer
	if err := junit.Write(&buf, report, wopts); err != nil {
		_, _ = fmt.Fprintf(stderr, "tap2junit: %v\n", err)
		return exitIO
	}
	if c.output == "" || c.output == "-" {
		_, err = stdout.Write(buf.Bytes())
	} else {
		err = writeFileAtomic(c.output, buf.Bytes())
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "tap2junit: %v\n", err)
		return exitIO
	}
	if c.fail && !tap2junit.SummaryOf(report).OK() {
		return exitFailed
	}
	return exitOK
}

func usageError(stderr io.Writer, msg string) int {
	_, _ = fmt.Fprintf(stderr, "tap2junit: %s\nRun \"tap2junit -h\" for usage.\n", msg)
	return exitUsage
}

// options turns the flags into converter and writer options, and checks the values.
func (c *config) options() (convert.Options, junit.WriteOptions, error) {
	opts := convert.Options{
		SuiteName:         c.name,
		Classname:         c.classname,
		ClassnameFromPath: c.classnameFromPath,
		Package:           c.pkg,
		TodoAsFailure:     c.todoFailure,
	}
	wopts := junit.WriteOptions{Compact: c.compact}
	switch c.subtests {
	case "flatten":
		opts.Subtests = convert.Flatten
	case "suites":
		opts.Subtests = convert.Suites
	default:
		return opts, wopts, fmt.Errorf("invalid -subtests %q: use flatten or suites", c.subtests)
	}
	switch c.root {
	case "testsuites":
		wopts.Root = junit.RootTestsuites
	case "testsuite":
		wopts.Root = junit.RootTestsuite
	default:
		return opts, wopts, fmt.Errorf("invalid -root %q: use testsuites or testsuite", c.root)
	}
	if c.timestamp {
		opts.Timestamp = time.Now()
		opts.Hostname, _ = os.Hostname()
	}
	return opts, wopts, nil
}

// suiteName is the default suite name for an input: its path as given, without the
// extension (like nodejs/tap2junit), or "stdin".
func suiteName(path string) string {
	if path == "-" {
		return "stdin"
	}
	return strings.TrimSuffix(path, filepath.Ext(path))
}

// readInput parses one input. With passthrough, everything read is also copied to
// stderr.
func readInput(path string, stdin io.Reader, stderr io.Writer, passthrough bool) ([]*tap.Document, error) {
	r := stdin
	if path != "-" {
		f, err := os.Open(path) //nolint:gosec // the path is the user's input file
		if err != nil {
			return nil, err
		}
		defer func() { _ = f.Close() }()
		r = f
	}
	if passthrough {
		r = io.TeeReader(r, stderr)
	}
	docs, err := tap.Parse(r)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	return docs, nil
}

// writeFileAtomic writes data to a temporary file next to path and renames it over
// path, so that a crash never leaves a half-written file.
func writeFileAtomic(path string, data []byte) (err error) {
	mode := os.FileMode(0o644)
	if st, statErr := os.Stat(path); statErr == nil {
		mode = st.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	if err = tmp.Chmod(mode); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// versionString returns the version set with -ldflags, else the module version recorded
// by "go install", else "dev".
func versionString() string {
	bi, _ := debug.ReadBuildInfo()
	return versionFrom(version, bi)
}

func versionFrom(version string, bi *debug.BuildInfo) string {
	if version != "dev" {
		return version
	}
	if bi != nil && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "dev"
}
