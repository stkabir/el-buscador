package rules

import (
	"slices"
	"testing"
)

func TestLinuxDistinguishesCase(t *testing.T) {
	c := testCatalog("/home/ana")
	if advice, ok := c.Explain("/USR/x", false); ok {
		t.Fatalf("/USR no es /usr: %+v", advice)
	}
	if !c.IsSynced("/home/ana/dropbox/x") {
		t.Fatal("el nombre del servicio se reconoce en cualquier forma")
	}
}

func TestParseUserDirs(t *testing.T) {
	got := parseUserDirs(`# comentario
XDG_DESKTOP_DIR="$HOME/Escritorio"
XDG_DOCUMENTS_DIR="/datos/Documentos"
XDG_TEMPLATES_DIR="$HOME/"
XDG_MUSIC_DIR="relativa"
OTRA="$HOME/x"
`, "/home/ana")
	if want := []string{"/home/ana/Escritorio", "/datos/Documentos"}; !slices.Equal(got, want) {
		t.Fatalf("%q, quiero %q", got, want)
	}
}

func TestLinuxCatalog(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "relativa") // la especificación pide ignorarla
	c := testCatalog("/home/ana")
	for path, want := range map[string]Advice{
		"/swapfile":                           {Level: LevelKeep},
		"/var/lib/docker/overlay2":            {Level: LevelReview, Manual: true},
		"/home/ana/.local/share/Trash/files":  {Level: LevelReview, Manual: true},
		"/home/ana/.local/share/flatpak/app":  {Level: LevelKeep},
		"/home/ana/.local/share/keyrings/x":   {Level: LevelKeep},
		"/home/ana/.mozilla/firefox":          {Level: LevelKeep},
		"/home/ana/.config/app":               {Level: LevelReview},
		"/home/ana/.cache":                    {Level: LevelReview, Manual: true},
		"/home/ana/vm.qcow2":                  {Level: LevelReview, Manual: true},
		"/home/ana/.local/share/app/vm.qcow2": {Level: LevelReview, Manual: true},
	} {
		if advice, ok := c.Explain(path, false); !ok || advice.Level != want.Level || advice.Manual != want.Manual {
			t.Errorf("%s: %+v, %v", path, advice, ok)
		}
	}
}
