package architecture

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestRuntimeDependencyDirection(t *testing.T) {
	const module = "github.com/medsoft-united-system/hl7-import-client/internal/"
	allowed := map[string][]string{
		"domain":      {},
		"ports":       {"domain"},
		"application": {"domain", "ports"},
		"ui":          {"domain", "ports", "application"},
	}
	for _, source := range []string{"internal", "cmd"} {
		root := filepath.Join("..", "..", source)
		err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(root, name)
			if err != nil {
				return err
			}
			layer := strings.Split(filepath.ToSlash(rel), "/")[0]
			dependencies, checked := allowed[layer]
			checked = checked && source == "internal"
			file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, spec := range file.Imports {
				dependency, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return err
				}
				if checked && layer != "ui" && strings.HasPrefix(dependency, "fyne.io/") {
					t.Errorf("%s: Fyne must stay in UI", rel)
				}
				if strings.HasPrefix(dependency, module) {
					target := strings.Split(strings.TrimPrefix(dependency, module), "/")[0]
					if target == "testsupport" && !(source == "internal" && layer == "testsupport") {
						t.Errorf("%s: runtime must not import test support", name)
					}
					if checked && target != layer && !slices.Contains(dependencies, target) {
						t.Errorf("%s: %s must not depend on %s", rel, layer, dependency)
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
