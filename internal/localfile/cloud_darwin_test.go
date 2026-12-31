package localfile

import (
	"errors"
	"testing"

	"golang.org/x/sys/unix"
)

// La marca la pone el sistema y no se puede simular en el disco: se prueba la decisión.
func TestDatalessIsNeverOpened(t *testing.T) {
	stat := unix.Stat_t{Mode: unix.S_IFREG, Flags: sfDataless}
	if err := check(&stat); !errors.Is(err, ErrCloudOnly) {
		t.Fatal(err)
	}
	stat.Flags = 0
	if err := check(&stat); err != nil {
		t.Fatal(err)
	}
}
