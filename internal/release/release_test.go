package release

import "testing"

func TestNextTagPre(t *testing.T) {
	cases := []struct{ latest, bump, pre, want string }{
		{"", "patch", "", "v0.1.0"},
		{"", "patch", "beta", "v0.1.0-beta"},
		{"v1.2.3", "patch", "", "v1.2.4"},
		{"v1.2.3", "minor", "", "v1.3.0"},
		{"v1.2.3", "major", "", "v2.0.0"},
		{"v0.1.2-beta", "patch", "", "v0.1.2"},
		{"v0.1.2-beta.2", "patch", "", "v0.1.2"},
		{"v0.1.2-beta", "patch", "beta", "v0.1.2-beta.1"},
		{"v0.1.2-beta.1", "patch", "beta", "v0.1.2-beta.2"},
		{"v0.1.2", "patch", "beta", "v0.1.3-beta"},
		{"v0.1.2", "minor", "rc", "v0.2.0-rc"},
		{"v0.1.2-beta.1", "minor", "beta", "v0.2.0-beta"},
	}
	for _, c := range cases {
		got, err := NextTagPre(c.latest, c.bump, c.pre)
		if err != nil || got != c.want {
			t.Fatalf("NextTagPre(%q,%q,%q) = %q, %v; want %q", c.latest, c.bump, c.pre, got, err, c.want)
		}
	}
}
