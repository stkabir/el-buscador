package devtrash

import (
	"path/filepath"
	"testing"

	"el-buscador/internal/rules"
)

// Las apps instaladas y las extensiones traen node_modules con package.json, pero
// borrarlos las rompe.
func TestSkipsInstalledAppFolders(t *testing.T) {
	root := tempDir(t)
	for _, dir := range []string{`AppData\Roaming\npm`, `Program Files\app`, `.vscode\extensions\ext`, `.windsurf\extensions\ext`, `tools\editor\resources\app`} {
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
	local := filepath.Join(root, "AppData", "Local")
	write(t, filepath.Join(local, "npm-cache", "a.bin"), trashSize)
	write(t, filepath.Join(local, "Docker", "disk.vhdx"), trashSize)

	report := analyze(t, root, rules.Env{Home: root, LocalAppData: local})
	levels := map[string]rules.Level{}
	for _, finding := range report.Findings {
		if finding.Category != CategoryCache {
			t.Errorf("Category = %s", finding.Category)
		}
		levels[finding.Kind] = finding.Advice.Level
	}
	if levels["npm"] != rules.LevelSafe || levels["Docker"] != rules.LevelReview {
		t.Errorf("levels = %v", levels)
	}
}
