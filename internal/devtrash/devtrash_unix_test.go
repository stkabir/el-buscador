//go:build darwin || linux

package devtrash

import (
	"path/filepath"
	"testing"

	"el-buscador/internal/rules"
)

func TestSkipsInstalledAppFolders(t *testing.T) {
	root := tempDir(t)
	for _, dir := range []string{"usr/lib/node", "opt/app", ".vscode/extensions/ext", ".config/app", "tools/editor/" + electronApp} {
		write(t, filepath.Join(root, dir, "package.json"), 2)
		write(t, filepath.Join(root, dir, "package-lock.json"), 2)
		write(t, filepath.Join(root, dir, "node_modules", "dep.bin"), trashSize)
	}
	if report := analyze(t, root, rules.Env{}); len(report.Findings) != 0 {
		t.Errorf("Findings = %+v", report.Findings)
	}
}

func TestFindsCaches(t *testing.T) {
	root := tempDir(t)
	env := rules.Env{Home: root}
	write(t, filepath.Join(root, ".npm", "_cacache", "a.bin"), trashSize)
	write(t, filepath.Join(dockerFolder(env), "disco.raw"), trashSize)

	levels := map[string]rules.Level{}
	for _, finding := range analyze(t, root, env).Findings {
		if finding.Category != CategoryCache {
			t.Errorf("Category = %s", finding.Category)
		}
		levels[finding.Kind] = finding.Advice.Level
	}
	if levels["npm"] != rules.LevelSafe || levels["Docker"] != rules.LevelReview {
		t.Errorf("levels = %v", levels)
	}
}

// Los programas instalados por el sistema traen node_modules que no son de un proyecto.
func TestSystemFoldersAreSkipped(t *testing.T) {
	root := tempDir(t)
	project := filepath.Join(root, "disco", "var", "lib", "app")
	write(t, filepath.Join(project, "package.json"), 2)
	write(t, filepath.Join(project, "package-lock.json"), 2)
	write(t, filepath.Join(project, "node_modules", "dep.bin"), trashSize)
	catalog := rules.New(rules.Env{Home: "/casa/ana", Drives: []string{filepath.Join(root, "disco")}})
	if !catalog.IsSystemPath(project) {
		t.Fatalf("%s debía ser del sistema", project)
	}
}
