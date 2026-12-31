package disk

import (
	"slices"
	"testing"
)

const sampleMounts = `22 1 8:2 / / rw,relatime shared:1 - ext4 /dev/sda2 rw
23 22 0:21 / /proc rw,nosuid shared:2 - proc proc rw
24 22 8:1 / /boot/efi rw,relatime shared:3 - vfat /dev/sda1 rw
25 22 7:0 / /snap/core/1 ro,nodev shared:4 - squashfs /dev/loop0 ro
26 22 8:17 / /media/ana/Disco\040Grande rw,relatime shared:5 - ext4 /dev/sdb1 rw
27 22 8:17 /fotos /srv/fotos rw,relatime shared:5 - ext4 /dev/sdb1 rw
28 22 8:33 / /media/ana/USB rw,relatime shared:6 - vfat /dev/sdc1 rw
29 22 0:50 / /mnt/red rw,relatime shared:7 - nfs4 servidor:/datos rw
30 22 0:40 /@home /home rw,relatime shared:8 - btrfs /dev/sdd1 rw
31 22 8:49 / /mnt/respaldo ro,relatime shared:9 - ext4 /dev/sde1 ro
32 22 0:60 / /run/user/1000/gvfs rw,nosuid shared:10 - fuse.gvfsd-fuse gvfsd-fuse rw
línea rota
`

func TestSelectMountsKeepsOnlyRealDisks(t *testing.T) {
	got := selectMounts(parseMounts(sampleMounts), func(source string) bool { return source == "/dev/sdc1" })
	want := []string{"/", "/media/ana/Disco Grande", "/home"}
	if !slices.Equal(got, want) {
		t.Fatalf("%q, quiero %q", got, want)
	}
}

func TestMountPointsReadsThisSystem(t *testing.T) {
	points := MountPoints()
	if !slices.Contains(points, "/") || !slices.Contains(points, "/proc") {
		t.Fatalf("%q", points)
	}
}
