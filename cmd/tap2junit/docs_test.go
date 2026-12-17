// SPDX-License-Identifier: BSD-2-Clause

package main

import (
	"flag"
	"os"
	"regexp"
	"testing"
)

func TestReadmeDocumentsEveryFlag(t *testing.T) {
	b, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	readme := string(b)
	fs, _ := newFlagSet()
	fs.VisitAll(func(f *flag.Flag) {
		re := regexp.MustCompile("`-" + regexp.QuoteMeta(f.Name) + "[` ]")
		if !re.MatchString(readme) {
			t.Errorf("README.md does not document flag -%s", f.Name)
		}
	})
}
