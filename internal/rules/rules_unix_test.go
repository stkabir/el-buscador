//go:build darwin || linux

package rules

import (
	"path/filepath"
	"testing"
)

func testCatalog(home string) *Catalog {
	env := envFor(home)
	env.Drives = []string{"/", "/disco"}
	env.SyncRoots = append(env.SyncRoots, "/disco/Nube")
	return New(env)
}

func TestSystemFoldersAreNeverTouched(t *testing.T) {
	c := testCatalog("/casa/ana")
	for _, path := range []string{"/usr/bin/ls", "/etc/hosts", "/bin", "/sbin/x", "/opt/app/x.iso", "/var/lib/x", "/disco/usr/lib/x"} {
		if advice, ok := c.Explain(path, false); !ok || advice.Level != LevelKeep {
			t.Errorf("%s: %v, %v", path, advice.Level, ok)
		}
		if !c.IsSystemPath(path) {
			t.Errorf("%s debía ser del sistema", path)
		}
	}
}

// Fuera de Windows ninguna regla general dice Seguro: el sistema deja borrar archivos en
// uso. Solo la basura dev, que se comprueba aparte, puede serlo.
func TestNoGeneralRuleIsSafe(t *testing.T) {
	c := testCatalog("/casa/ana")
	for path, rule := range c.paths {
		if rule.advice.Level == LevelSafe || (rule.self != nil && !rule.self.Manual) {
			t.Errorf("%s: %+v", path, rule)
		}
	}
	for name, advice := range extensions {
		if advice.Level == LevelSafe {
			t.Errorf("%s es Seguro", name)
		}
	}
}

func TestUnknownStaysUnclassified(t *testing.T) {
	c := testCatalog("/casa/ana")
	for _, path := range []string{"/casa/ana/Documentos/tesis.odt", "/casa/ana", "/casa", "/", "/disco/fotos/a.jpg"} {
		if advice, ok := c.Explain(path, false); ok {
			t.Errorf("%s: %+v", path, advice)
		}
	}
}

// En algunos Linux la carpeta del usuario vive en /var/home: las reglas de /var no aplican.
func TestHomeInsideSystemFolder(t *testing.T) {
	c := testCatalog("/var/home/ana")
	if advice, ok := c.Explain("/var/home/ana/proyecto", true); ok {
		t.Fatalf("%+v", advice)
	}
	if c.IsSystemPath("/var/home/ana/proyecto") || !c.IsSystemPath("/var/lib/x") {
		t.Fatal("IsSystemPath")
	}
}

func TestTempIsReviewButItsFolderStays(t *testing.T) {
	c := testCatalog("/casa/ana")
	for _, folder := range c.env.TempDirs {
		if advice, ok := c.Explain(filepath.Join(folder, "x"), false); !ok || advice.Level != LevelReview || advice.Manual {
			t.Errorf("%s/x: %+v", folder, advice)
		}
		if advice, ok := c.Explain(folder, true); !ok || !advice.Manual {
			t.Errorf("%s: %+v", folder, advice)
		}
	}
}

func TestKeysAreKept(t *testing.T) {
	c := testCatalog("/casa/ana")
	for _, path := range []string{"/casa/ana/.ssh/id_ed25519", "/casa/ana/.gnupg/x"} {
		if advice, ok := c.Explain(path, false); !ok || advice.Level != LevelKeep {
			t.Errorf("%s: %+v", path, advice)
		}
	}
}

func TestIsSynced(t *testing.T) {
	c := testCatalog("/casa/ana")
	for path, want := range map[string]bool{
		"/casa/ana/Dropbox/a":            true,
		"/casa/ana/Dropbox (Personal)/a": true,
		"/casa/ana/OneDrive - Empresa/a": true,
		"/casa/ana/Nextcloud":            true,
		"/disco/Google Drive/a":          true,
		"/disco/Nube/a":                  true,
		"/disco/Nube2/a":                 false,
		"/casa/ana/Documentos/Dropbox/a": false,
		"/casa/ana":                      false,
		"/":                              false,
	} {
		if got := c.IsSynced(path); got != want {
			t.Errorf("IsSynced(%q) = %v", path, got)
		}
	}
	if advice, ok := c.Explain("/casa/ana/Dropbox/a.txt", false); !ok || advice.Level != LevelReview || !advice.Synced {
		t.Fatalf("%+v", advice)
	}
}

func TestEveryAdviceHasBothLanguages(t *testing.T) {
	c := testCatalog("/casa/ana")
	check := func(name string, advice Advice) {
		if advice.Reason.ES == "" || advice.Reason.EN == "" || (advice.Action.ES == "") != (advice.Action.EN == "") {
			t.Errorf("%s: %+v", name, advice)
		}
		if advice.Manual && advice.Action.ES == "" {
			t.Errorf("%s: es manual y no dice cómo", name)
		}
	}
	for path, rule := range c.paths {
		check(path, rule.advice)
		if rule.self != nil {
			check(path, *rule.self)
		}
	}
	for name, advice := range extensions {
		check(name, advice)
	}
}

func TestEmptyEnvDoesNotCreateRules(t *testing.T) {
	if c := New(Env{}); len(c.paths) != 0 {
		t.Fatalf("%v", c.paths)
	}
}

func TestEnvFromOSIsComplete(t *testing.T) {
	env := EnvFromOS()
	if env.SystemDrive != "/" || env.Home == "" || len(env.Drives) == 0 || env.Drives[0] != "/" || len(env.TempDirs) == 0 {
		t.Fatalf("%+v", env)
	}
}
