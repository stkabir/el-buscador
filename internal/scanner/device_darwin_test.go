package scanner

import (
	"testing"

	"golang.org/x/sys/unix"

	"el-buscador/internal/localfile"
)

const sfDataless = 0x40000000

func setDevice(stat *unix.Stat_t, device uint64) { stat.Dev = int32(device) }

// /Users está en el volumen de datos y se ve desde "/" por un enlace especial: se recorre
// una vez ahí, y nunca otra por /System/Volumes/Data.
func TestFirmlinksCountOnce(t *testing.T) {
	kinds := map[string]entryKind{}
	read := newDirReader("/")
	collect := func(prefix string) func(rawEntry) {
		return func(entry rawEntry) { kinds[prefix+entry.name] = classify(entry.attrs, 0) }
	}
	if err := read("/", collect("/")); err != nil {
		t.Fatal(err)
	}
	if err := read("/System", collect("/System/")); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]entryKind{"/Users": kindDir, "/Applications": kindDir, "/System": kindDir, "/System/Volumes": kindLink, "/dev": kindLink} {
		if got, ok := kinds[path]; !ok || got != want {
			t.Errorf("%s = %v (%v), quiero %v", path, got, ok, want)
		}
	}
}

// Lo que está solo en iCloud se mide por sus datos, y sus carpetas no se listan: hacerlo
// las descargaría.
func TestDatalessIsMeasuredWithoutOpening(t *testing.T) {
	var limits boundary
	file := unix.Stat_t{Mode: unix.S_IFREG, Size: 5 << 20, Flags: sfDataless}
	if !localfile.IsCloudOnly(&file) {
		t.Fatal("no reconoce la marca")
	}
	entry := limits.entry("/a.mov", "a.mov", &file)
	if size, cloud := measure(entry.attrs, entry.endOfFile, entry.allocated); size != 0 || cloud != 5<<20 {
		t.Fatalf("%d, %d", size, cloud)
	}
	if entry.attrs&cloudOnlyAttrs == 0 {
		t.Fatal("debe quedar marcado como solo en la nube")
	}
	folder := unix.Stat_t{Mode: unix.S_IFDIR, Flags: sfDataless}
	if classify(limits.entry("/nube", "nube", &folder).attrs, 0) != kindLink {
		t.Fatal("no debe recorrerse")
	}
}
