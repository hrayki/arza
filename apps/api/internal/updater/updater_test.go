package updater

import "testing"

func TestVersionsCompareTheSameWayForServerAndLauncher(t *testing.T) {
	for _, c := range []struct {
		a, b        string
		newer, same bool
	}{
		{"v0.2.2", "0.2.3", false, false},
		{"v0.2.3", "0.2.3", false, true},
		{"v0.2.10", "0.2.9", true, false},
		{"v1.0.0", "0.9.9", true, false},
		{"v0.6.0", "0.6.0-rc1", true, false},
		{"v0.6.0-rc1", "0.5.0", true, false},
		{"v0.6.0-rc1", "0.6.0", false, false},
		{"v0.6.0-rc.10", "v0.6.0-rc.9", true, false},
		{"v0.3.0", "dev", false, false},
		{"dev", "v0.3.0", false, false},
		{"v0.6", "0.5.0", false, false},
		{"", "0.5.0", false, false},
	} {
		if got := Newer(c.a, c.b); got != c.newer {
			t.Errorf("%q newer than %q: %v", c.a, c.b, got)
		}
		if got := Same(c.a, c.b); got != c.same {
			t.Errorf("%q same as %q: %v", c.a, c.b, got)
		}
	}
}
