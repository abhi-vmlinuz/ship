package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadProjectConfig(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "ship.toml"), []byte(`
name = "tquery"
forge = "github"
owner = "abhi-vmlinuz"
repo = "tquery"

[build]
adapter = "go"
targets = ["linux/amd64"]
bins = ["tq=."]

[version]
ldflags = "-X main.version={{version}}"
files = [{ path = "cmd/cli.go", pattern = 'const Version = "{{version}}"' }]

[payload]
files = ["man/tq.1"]
`), 0o644)
	p, err := LoadProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "tquery" || p.Build.Adapter != "go" || len(p.Version.Files) != 1 {
		t.Fatalf("project = %+v", p)
	}
	if p.Version.Files[0].Pattern != `const Version = "{{version}}"` {
		t.Fatalf("pattern = %q", p.Version.Files[0].Pattern)
	}
	if p.Path != dir {
		t.Fatalf("path = %q", p.Path)
	}
}

func TestLoadProjectRejectsUnknownKeys(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "ship.toml"), []byte("nmae = \"typo\"\n"), 0o644)
	if _, err := LoadProject(dir); err == nil {
		t.Fatal("want error for unknown key")
	}
}

func TestPackageConfig(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "ship.toml"), []byte("[package]\nformats = [\"deb\", \"rpm\"]\nmaintainer = \"me\"\n"), 0o644)
	p, err := LoadProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(p.Package.Formats, ",") != "deb,rpm" || p.Package.Maintainer != "me" {
		t.Fatalf("package = %+v", p.Package)
	}
}

func TestEffectiveFormatsDefaults(t *testing.T) {
	var pk ProjectPackage
	if got := strings.Join(pk.EffectiveFormats(), ","); got != "tar.gz" {
		t.Fatalf("formats = %q", got)
	}
}

func TestSaveProjectRoundTrip(t *testing.T) {
	dir := t.TempDir()
	in := Project{Name: "x", Build: ProjectBuild{Adapter: "go", Bins: []string{"x=."}}}
	if err := SaveProject(dir, in); err != nil {
		t.Fatal(err)
	}
	out, err := LoadProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	if out.Name != "x" || out.Build.Bins[0] != "x=." {
		t.Fatalf("out = %+v", out)
	}
}

func TestPackagePayloadAndScriptsConfig(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "ship.toml"), []byte(`
[package]
formats = ["deb", "rpm"]
group = "demo"
user = "demo"

[[package.files]]
source = "deploy/unit"
path = "usr/lib/systemd/system/demo.service"
mode = "0644"
config = false

[[package.files]]
source = "deploy/demo.conf"
path = "etc/demo/demo.conf"
config = true

[package.scripts]
preinst = "packaging/preinst.sh"
postinst = "packaging/postinst.sh"
pre = "packaging/pre.sh"
post = "packaging/post.sh"
install = "packaging/install.sh"
remove = "packaging/remove.sh"
`), 0o644)
	p, err := LoadProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	if p.Package.Group != "demo" || p.Package.User != "demo" {
		t.Fatalf("accounts = %q/%q", p.Package.Group, p.Package.User)
	}
	if len(p.Package.Files) != 2 || p.Package.Files[1].Path != "etc/demo/demo.conf" || !p.Package.Files[1].Config {
		t.Fatalf("files = %+v", p.Package.Files)
	}
	if p.Package.Scripts == nil || p.Package.Scripts.Preinst != "packaging/preinst.sh" || p.Package.Scripts.Install != "packaging/install.sh" {
		t.Fatalf("scripts = %+v", p.Package.Scripts)
	}
}

func TestProjectUpdatePolicy(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "ship.toml"), []byte("[update]\nenabled = true\nowner = 'me'\nrepo = 'app'\nbinary = 'app'\npublic_key = 'RW'\nhealth_command = ['--version']\n"), 0o644)
	p, err := LoadProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Update.Enabled || p.Update.Owner != "me" || p.Update.HealthCommand[0] != "--version" {
		t.Fatalf("update = %+v", p.Update)
	}
}
