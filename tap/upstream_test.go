// SPDX-License-Identifier: BSD-2-Clause

package tap

import (
	"os"
	"path/filepath"
	"testing"
)

// TestUpstreamFixtures parses the real-world samples copied from nodejs/tap2junit.
func TestUpstreamFixtures(t *testing.T) {
	want := map[string]struct {
		tests, notOK int
		version      int
		bailOut      bool
	}{
		"test-bailout.tap":     {3, 0, 13, true},
		"test-nested.tap":      {1, 0, 13, false},
		"test-plan-at-end.tap": {5, 1, 13, false},
		"test-tap12.tap":       {5, 1, 12, false},
		"test.tap":             {2370, 1, 13, false},
		"test2.tap":            {1, 1, 13, false},
		"test3.tap":            {2367, 1, 13, false},
		"test4.tap":            {9, 1, 13, false},
		"yaml-block.tap":       {1, 1, 13, false},
	}
	files, err := filepath.Glob("../testdata/upstream/*.tap")
	if err != nil || len(files) != len(want) {
		t.Fatalf("found %d fixtures (%v), want %d", len(files), err, len(want))
	}
	for _, f := range files {
		name := filepath.Base(f)
		w, ok := want[name]
		if !ok {
			t.Errorf("unexpected fixture %s", name)
			continue
		}
		t.Run(name, func(t *testing.T) {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			docs := parseString(t, string(b))
			if len(docs) != 1 {
				t.Fatalf("got %d streams, want 1", len(docs))
			}
			d := docs[0]
			notOK := 0
			for _, tp := range d.Tests {
				if !tp.OK {
					notOK++
				}
			}
			if len(d.Tests) != w.tests || notOK != w.notOK || d.Version != w.version || (d.BailOut != nil) != w.bailOut {
				t.Errorf("tests=%d notOK=%d version=%d bail=%v, want %+v", len(d.Tests), notOK, d.Version, d.BailOut != nil, w)
			}
			if len(d.Problems) != 0 {
				t.Errorf("problems: %v", d.Problems)
			}
			if len(d.Extra) != 0 {
				t.Errorf("extra lines: %q", d.Extra)
			}
		})
	}
}

// TestUpstreamNested is real `node --test` output: headers at the parent's indentation,
// leaf headers, and subtests nested three levels deep.
func TestUpstreamNested(t *testing.T) {
	b, err := os.ReadFile("../testdata/upstream/test-nested.tap")
	if err != nil {
		t.Fatal(err)
	}
	d := parseString(t, string(b))[0]
	want := "+1 parent [parent: +1 top level 1; +2 top level 2; -3 nested [nested: +1 nested 1; -2 nested 2]; +4 top level 4]"
	if got := dump(d); got != want {
		t.Errorf("\n got  %s\n want %s", got, want)
	}
	failing := d.Tests[0].Subtest.Tests[2].Subtest.Tests[1]
	if failing.YAML["failureType"] != "cancelledByParent" {
		t.Errorf("YAML of the failing test: %v", failing.YAML)
	}
	if _, ok := failing.YAML["stack"].(string); !ok {
		t.Errorf("stack should be a string: %#v", failing.YAML["stack"])
	}
}
