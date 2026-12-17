// SPDX-License-Identifier: BSD-2-Clause

package junit

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestSampleValidatesAgainstSchema checks the writer's output against the Jenkins XSD.
// It's skipped when xmllint isn't installed (Phase 5 adds the check for all golden files).
func TestSampleValidatesAgainstSchema(t *testing.T) {
	xmllint, err := exec.LookPath("xmllint")
	if err != nil {
		t.Skip("xmllint not installed")
	}
	dir := t.TempDir()
	for name, opts := range map[string]WriteOptions{
		"indented.xml": {}, "compact.xml": {Compact: true}, "suite.xml": {Root: RootTestsuite},
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(write(t, sample(), opts)), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(xmllint, "--noout", "--schema", "../testdata/schema/junit-10.xsd", path).CombinedOutput()
		if err != nil {
			t.Errorf("%s: %v\n%s", name, err, out)
		}
	}
}
