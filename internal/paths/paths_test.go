package paths

import (
	"runtime"
	"testing"
)

func TestCaseRules(t *testing.T) {
	// Solo Linux distingue mayúsculas.
	folds := runtime.GOOS != "linux"
	if Same("Fotos", "fotos") != folds || (Key("Fotos") == Key("fotos")) != folds {
		t.Fatalf("Same o Key no respetan %s", runtime.GOOS)
	}
	base := Join(Separator, "Fotos")
	if Inside(Join(Join(Separator, "fotos"), "a.jpg"), base) != folds {
		t.Fatalf("Inside no respeta %s", runtime.GOOS)
	}
}

func TestInsideRespectsBoundaries(t *testing.T) {
	folder := Join(Separator+"datos", "Fotos")
	for path, want := range map[string]bool{
		Join(folder, "a.jpg"):               true,
		Join(Join(folder, "2019"), "a.jpg"): true,
		folder:                              false,
		folder + "2":                        false,
		Separator + "datos":                 false,
	} {
		if got := Inside(path, folder); got != want {
			t.Errorf("Inside(%q) = %v", path, got)
		}
		if got := Inside(path, folder+Separator); got != want {
			t.Errorf("Inside(%q) con diagonal final = %v", path, got)
		}
	}
	if !Inside(folder, Separator) {
		t.Error("todo está dentro de la raíz")
	}
}

func TestJoinDoesNotDoubleSeparator(t *testing.T) {
	if got := Join(Separator, "a"); got != Separator+"a" {
		t.Fatal(got)
	}
	if got := Join(Separator+"a", "b"); got != Separator+"a"+Separator+"b" {
		t.Fatal(got)
	}
}
