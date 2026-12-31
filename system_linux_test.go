package main

import "testing"

func TestNamespacesBlocked(t *testing.T) {
	const (
		ubuntu = "/proc/sys/kernel/apparmor_restrict_unprivileged_userns"
		debian = "/proc/sys/kernel/unprivileged_userns_clone"
		limit  = "/proc/sys/user/max_user_namespaces"
	)
	for _, c := range []struct {
		settings map[string]string
		want     bool
	}{
		{map[string]string{}, false},
		{map[string]string{ubuntu: "0", debian: "1", limit: "63000"}, false},
		{map[string]string{ubuntu: "1"}, true},
		{map[string]string{debian: "0"}, true},
		{map[string]string{limit: "0"}, true},
	} {
		if got := namespacesBlocked(func(path string) string { return c.settings[path] }); got != c.want {
			t.Errorf("%v = %v", c.settings, got)
		}
	}
}
