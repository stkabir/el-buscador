package disk

import (
	"slices"
	"testing"

	"golang.org/x/sys/unix"
)

func TestSelectMountsKeepsOnlyRealDisks(t *testing.T) {
	const local = unix.MNT_LOCAL
	got := selectMounts([]mountEntry{
		{"/", "apfs", local | unix.MNT_RDONLY},
		{"/dev", "devfs", local | unix.MNT_DONTBROWSE},
		{"/System/Volumes/Data", "apfs", local | unix.MNT_DONTBROWSE},
		{"/System/Volumes/VM", "apfs", local | unix.MNT_DONTBROWSE},
		{"/Volumes/Respaldo", "hfs", local},
		{"/Volumes/Instalador", "hfs", local | unix.MNT_RDONLY},
		{"/Volumes/red", "smbfs", 0},
		{"/Volumes/oculto", "apfs", local | unix.MNT_DONTBROWSE},
	})
	if want := []string{"/", "/Volumes/Respaldo"}; !slices.Equal(got, want) {
		t.Fatalf("%q, quiero %q", got, want)
	}
}
