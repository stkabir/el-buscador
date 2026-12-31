package rules

import "testing"

func TestMacCatalog(t *testing.T) {
	c := testCatalog("/Users/ana")
	for path, want := range map[string]Advice{
		"/System/Library/x":                                                {Level: LevelKeep},
		"/Library/Fonts/x":                                                 {Level: LevelKeep},
		"/library/fonts/x":                                                 {Level: LevelKeep},
		"/Applications/Safari.app":                                         {Level: LevelKeep},
		"/private/var/vm/sleepimage":                                       {Level: LevelKeep},
		"/Users/ana/Library/Mobile Documents/x":                            {Level: LevelReview, Synced: true},
		"/Users/ana/Library/CloudStorage/Dropbox/a":                        {Level: LevelReview, Synced: true},
		"/Users/ana/Library/Keychains/login":                               {Level: LevelKeep},
		"/Users/ana/Library/Mail/V10":                                      {Level: LevelKeep},
		"/Users/ana/Library/Application Support/MobileSync/Backup/x":       {Level: LevelReview, Manual: true},
		"/Users/ana/Library/Containers/com.docker.docker/Data":             {Level: LevelReview, Manual: true},
		"/Users/ana/Library/Containers/otra.app":                           {Level: LevelReview},
		"/Users/ana/.Trash/a":                                              {Level: LevelReview, Manual: true},
		"/Users/ana/Downloads/app.dmg":                                     {Level: LevelReview},
		"/Users/ana/Pictures/Fotos.photoslibrary/originals/a.heic":         {Level: LevelKeep},
		"/Users/ana/Downloads/Juego.app/Contents/Resources/datos.iso":      {Level: LevelKeep},
		"/Users/ana/Documents/Final.fcpbundle/01/Original Media/video.mov": {Level: LevelKeep},
	} {
		advice, ok := c.Explain(path, false)
		if !ok || advice.Level != want.Level || advice.Manual != want.Manual || advice.Synced != want.Synced {
			t.Errorf("%s: %+v, %v", path, advice, ok)
		}
	}
}

func TestInsidePackage(t *testing.T) {
	for path, want := range map[string]bool{
		"/Users/ana/Fotos.photoslibrary":   false, // la biblioteca completa
		"/Users/ana/Fotos.photoslibrary/a": true,
		"/Users/ana/.app/x":                false, // solo la extensión no es un paquete
		"/Users/ana/app/x":                 false,
		"/":                                false,
	} {
		if got := InsidePackage(path); got != want {
			t.Errorf("InsidePackage(%q) = %v", path, got)
		}
	}
}
