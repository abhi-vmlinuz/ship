package config

import (
	"strings"
	"testing"
)

func TestConfigDirUsesXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg")
	if got := ConfigDir(); got != "/tmp/xdg/ship" {
		t.Fatalf("ConfigDir = %q", got)
	}
}

func TestLoadGlobalDefaults(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	g, err := LoadGlobal()
	if err != nil {
		t.Fatal(err)
	}
	if g.Build.Concurrency != 4 {
		t.Fatalf("concurrency = %d", g.Build.Concurrency)
	}
	if strings.Join(g.Build.Targets, ",") != "linux/amd64,linux/arm64" {
		t.Fatalf("targets = %v", g.Build.Targets)
	}
}

func TestRegistryRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := SaveRegistry([]string{"/a", "/b", "/a"}); err != nil {
		t.Fatal(err)
	}
	got, err := LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "/a,/b" {
		t.Fatalf("registry = %v", got)
	}
}
