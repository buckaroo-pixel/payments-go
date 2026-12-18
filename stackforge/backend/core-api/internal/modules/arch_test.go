package modules_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

const modulesPrefix = "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/"

// TestModulesDoNotImportEachOther — охранное правило архитектуры: модуль
// видит соседей только через свои порты, а склеивает их composition/bridge.
// Любой импорт modules/<другой> из modules/<этот> — нарушение.
func TestModulesDoNotImportEachOther(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		parts := strings.Split(filepath.ToSlash(path), "/")
		if len(parts) < 2 {
			return nil
		}
		own := parts[0]

		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			if !strings.HasPrefix(p, modulesPrefix) {
				continue
			}
			other := strings.SplitN(strings.TrimPrefix(p, modulesPrefix), "/", 2)[0]
			if other != own {
				t.Errorf("%s: модуль %q импортирует модуль %q (%s)", path, own, other, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
