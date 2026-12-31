package scanner

import (
	"os"
	"testing"

	"golang.org/x/sys/unix"
)

func setDevice(stat *unix.Stat_t, device uint64) { stat.Dev = device }

func TestScanSkipsVirtualDisks(t *testing.T) {
	skip := skippedMounts("/")
	if !skip["/proc"] || skip["/"] {
		t.Fatalf("%v", skip)
	}
	read := newDirReader("/")
	err := read("/", func(entry rawEntry) {
		if entry.name == "proc" && classify(entry.attrs, 0) != kindLink {
			t.Error("/proc no se recorre")
		}
	})
	if err != nil && !os.IsPermission(err) {
		t.Fatal(err)
	}
}
