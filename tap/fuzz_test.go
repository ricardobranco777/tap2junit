// SPDX-License-Identifier: BSD-2-Clause

package tap

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// FuzzParse checks that Parse never panics and always returns at least one document.
func FuzzParse(f *testing.F) {
	for _, pattern := range []string{"../testdata/*.tap", "../testdata/upstream/*.tap"} {
		files, _ := filepath.Glob(pattern)
		for _, name := range files {
			if b, err := os.ReadFile(name); err == nil {
				f.Add(b)
			}
		}
	}
	for _, s := range []string{
		"",
		"TAP version 13\n1..2\nok 1 - a\nnot ok 2 - b # TODO x\n  ---\n  message: m\n  ...\n",
		"# Subtest: a\n    ok 1\n    1..1\nok 1 - a\n",
		"ok 1 \\# \\\\ # skip \\#\n",
		"Bail out!\nok 1\n",
		"    ok 1\n        ok 2\n    ok 3\nok 4\n",
		"not ok 1\n  ---\n  a: |\n    ...\n",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		docs, err := Parse(strings.NewReader(string(data)))
		if err != nil {
			t.Fatalf("Parse returned an error for in-memory input: %v", err)
		}
		if len(docs) == 0 {
			t.Fatal("no documents")
		}
	})
}
