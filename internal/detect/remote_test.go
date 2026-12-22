package detect

import "testing"

func TestParseRemote(t *testing.T) {
	cases := []struct{ in, forge, owner, repo string }{
		{"git@github.com:abhi-vmlinuz/tquery.git", "github", "abhi-vmlinuz", "tquery"},
		{"https://github.com/abhi-vmlinuz/ports.git", "github", "abhi-vmlinuz", "ports"},
		{"https://gitlab.com/u/p.git", "gitlab", "u", "p"},
		{"git@gitlab.com:group/subgroup/p.git", "gitlab", "group/subgroup", "p"},
	}
	for _, c := range cases {
		f, o, r, err := ParseRemote(c.in)
		if err != nil || f != c.forge || o != c.owner || r != c.repo {
			t.Fatalf("%q -> %q %q %q %v", c.in, f, o, r, err)
		}
	}
	if _, _, _, err := ParseRemote("not a url"); err == nil {
		t.Fatal("want error")
	}
}
