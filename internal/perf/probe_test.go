//go:build windows

package perf

import (
	"os"
	"testing"
)

// TestProbeStartups sondea la lectura real de apps de inicio; solo corre con
// EL_BUSCADOR_PROBE_STARTUPS=1 y solo lee.
func TestProbeStartups(t *testing.T) {
	if os.Getenv("EL_BUSCADOR_PROBE_STARTUPS") == "" {
		t.Skip("define EL_BUSCADOR_PROBE_STARTUPS para sondear")
	}
	entries, err := NewSystem().Startups()
	if err != nil {
		t.Fatal(err)
	}
	enabled := 0
	for _, entry := range entries {
		if entry.Enabled {
			enabled++
		}
		t.Logf("%s [%s/%s] habilitada=%v toggle=%v", entry.Name, entry.Scope, entry.Kind, entry.Enabled, entry.CanToggle)
	}
	t.Logf("total %d, habilitadas %d", len(entries), enabled)
}
