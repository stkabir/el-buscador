package paths

import (
	"slices"
	"testing"
)

func TestWithoutAppImage(t *testing.T) {
	env := []string{
		"HOME=/home/ana", "APPDIR=/tmp/.mount_x", "APPIMAGE=/home/ana/a.AppImage", "OWD=/home/ana", "VACIA=",
		"PATH=/tmp/.mount_x/usr/bin:/usr/bin:/bin",
		"LD_LIBRARY_PATH=/tmp/.mount_x/usr/lib:/tmp/.mount_x/usr/lib64",
		"XDG_DATA_DIRS=/tmp/.mount_x/usr/share:/usr/share",
		"OTRA=/tmp/.mount_xyz/a",
	}
	want := []string{"HOME=/home/ana", "VACIA=", "PATH=/usr/bin:/bin", "XDG_DATA_DIRS=/usr/share", "OTRA=/tmp/.mount_xyz/a"}
	if got := withoutAppImage(env, "/tmp/.mount_x"); !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
	if got := withoutAppImage(env, ""); !slices.Equal(got, env) {
		t.Fatal("fuera de un AppImage no debe cambiar nada")
	}
}
