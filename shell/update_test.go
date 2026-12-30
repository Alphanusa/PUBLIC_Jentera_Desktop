package shell

import "testing"

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"1.0.1", "1.0.0", true}, {"1.10.0", "1.9.9", true}, {"2.0.0", "1.9.9", true},
		{"1.0.0", "1.0.0", false}, {"1.0.0", "1.0.1", false}, {"1.0.0", "dev", true},
		{"", "1.0.0", false}, {"besok", "1.0.0", false}, {"", "dev", false},
	} {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}
