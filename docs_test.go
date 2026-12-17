// SPDX-License-Identifier: BSD-2-Clause

package tap2junit_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ricardobranco777/tap2junit/tap"
)

func readDoc(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("docs/COMPATIBILITY.md")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCompatibilityMentionsRegressionFixtures(t *testing.T) {
	doc := readDoc(t)
	files, _ := filepath.Glob("testdata/regress_*.tap")
	if len(files) == 0 {
		t.Fatal("no regress fixtures found")
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".tap")
		if !strings.Contains(doc, name) {
			t.Errorf("docs/COMPATIBILITY.md does not mention %s", name)
		}
	}
}

func TestCompatibilityListsEveryProblemMessage(t *testing.T) {
	doc := readDoc(t)
	for _, m := range tap.ProblemMessages {
		if !strings.Contains(doc, "`"+m+"`") {
			t.Errorf("docs/COMPATIBILITY.md does not list %q", m)
		}
	}
}

func TestExportedIdentifiersHaveDocComments(t *testing.T) {
	for _, dir := range []string{".", "tap", "junit", "convert"} {
		fset := token.NewFileSet()
		pkgs, err := parser.ParseDir( //nolint:staticcheck // only syntax is needed, build tags are irrelevant
			fset, dir, func(fi os.FileInfo) bool {
				return !strings.HasSuffix(fi.Name(), "_test.go")
			}, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range pkgs {
			for _, f := range p.Files {
				for _, d := range f.Decls {
					switch d := d.(type) {
					case *ast.FuncDecl:
						if d.Name.IsExported() && d.Doc == nil {
							t.Errorf("%s: func %s has no doc comment", fset.Position(d.Pos()), d.Name)
						}
					case *ast.GenDecl:
						for _, s := range d.Specs {
							switch s := s.(type) {
							case *ast.TypeSpec:
								if s.Name.IsExported() && d.Doc == nil && s.Doc == nil {
									t.Errorf("%s: type %s has no doc comment", fset.Position(s.Pos()), s.Name)
								}
							case *ast.ValueSpec:
								for _, n := range s.Names {
									if n.IsExported() && d.Doc == nil && s.Doc == nil {
										t.Errorf("%s: %s has no doc comment", fset.Position(s.Pos()), n)
									}
								}
							}
						}
					}
				}
			}
		}
	}
}
