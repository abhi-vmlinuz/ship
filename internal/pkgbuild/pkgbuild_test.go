package pkgbuild

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func testInput(t *testing.T) Input {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "demo")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho hi\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return Input{
		Name: "demo", Version: "1.2.3", Arch: "amd64",
		BinaryPath: bin, OutDir: dir,
		Maintainer: "Me <me@example.com>", Description: "demo tool",
		License: "MIT", Homepage: "https://example.com",
	}
}

func TestArchMapping(t *testing.T) {
	cases := []struct{ format, arch, want string }{
		{"deb", "amd64", "amd64"},
		{"deb", "arm64", "arm64"},
		{"rpm", "amd64", "x86_64"},
		{"rpm", "arm64", "aarch64"},
		{"xbps", "amd64", "x86_64"},
	}
	for _, c := range cases {
		got, err := Arch(c.format, c.arch)
		if err != nil || got != c.want {
			t.Fatalf("%s/%s = %q %v", c.format, c.arch, got, err)
		}
	}
	if _, err := Arch("deb", "riscv64"); err == nil {
		t.Fatal("want error for unsupported arch")
	}
}

func TestBuildRejectsUnknownFormat(t *testing.T) {
	if _, err := Build("msi", testInput(t)); err == nil {
		t.Fatal("want error")
	}
}

func TestDebLayout(t *testing.T) {
	in := testInput(t)
	p, err := Build("deb", in)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(p) != "demo_1.2.3_amd64.deb" {
		t.Fatalf("path = %s", p)
	}
	if _, err := exec.LookPath("ar"); err != nil {
		t.Skip("ar not installed")
	}
	out, err := exec.Command("ar", "t", p).Output()
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Fields(string(out))
	want := []string{"debian-binary", "control.tar.gz", "data.tar.gz"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("members = %v", got)
	}
}

// readArchiveBytes returns the decompressed tar bytes of an archive that may
// be zstd, gzip or plain tar.
func readArchiveBytes(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	switch {
	case len(b) >= 2 && b[0] == 0x1f && b[1] == 0x8b:
		gz, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		out, err := io.ReadAll(gz)
		if err != nil {
			t.Fatal(err)
		}
		return out
	case len(b) >= 4 && b[0] == 0x28 && b[1] == 0xb5 && b[2] == 0x2f && b[3] == 0xfd:
		if _, err := exec.LookPath("zstd"); err != nil {
			t.Skip("zstd not installed to read the archive")
		}
		cmd := exec.Command("zstd", "-dc")
		cmd.Stdin = bytes.NewReader(b)
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		return out
	default:
		return b
	}
}

// archiveFile returns one entry of an archive, matching names with or without
// a leading ./.
func archiveFile(t *testing.T, path, name string) []byte {
	t.Helper()
	tr := tar.NewReader(bytes.NewReader(readArchiveBytes(t, path)))
	for {
		hdr, err := tr.Next()
		if err != nil {
			break
		}
		if strings.TrimPrefix(hdr.Name, "./") == name {
			b, err := io.ReadAll(tr)
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
	}
	t.Fatalf("entry %q not found in %s", name, path)
	return nil
}
func tarNames(t *testing.T, path string) []string {
	t.Helper()
	tr := tar.NewReader(bytes.NewReader(readArchiveBytes(t, path)))
	var names []string
	for {
		hdr, err := tr.Next()
		if err != nil {
			break
		}
		names = append(names, hdr.Name)
	}
	return names
}

func TestXbpsLayout(t *testing.T) {
	in := testInput(t)
	p, err := Build("xbps", in)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(p) != "demo-1.2.3_1.x86_64.xbps" {
		t.Fatalf("path = %s", p)
	}
	names := strings.Join(tarNames(t, p), ",")
	for _, want := range []string{"props.plist", "files.plist", "usr/bin/demo"} {
		if !strings.Contains(names, want) {
			t.Fatalf("missing %s in %s", want, names)
		}
	}
}

func TestXbpsPropsContent(t *testing.T) {
	in := testInput(t)
	p, err := Build("xbps", in)
	if err != nil {
		t.Fatal(err)
	}
	s := string(archiveFile(t, p, "props.plist"))
	for _, want := range []string{"demo-1.2.3_1", "x86_64", "Me &lt;me@example.com&gt;"} {
		if !strings.Contains(s, want) {
			t.Fatalf("props missing %q:\n%s", want, s)
		}
	}
}

func TestRpmBuild(t *testing.T) {
	if _, err := exec.LookPath("rpmbuild"); err != nil {
		t.Skip("rpmbuild not installed")
	}
	in := testInput(t)
	p, err := Build("rpm", in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(p, ".x86_64.rpm") {
		t.Fatalf("path = %s", p)
	}
}

func TestDebValidatedByDpkgDeb(t *testing.T) {
	if _, err := exec.LookPath("dpkg-deb"); err != nil {
		t.Skip("dpkg-deb not installed")
	}
	p, err := Build("deb", testInput(t))
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("dpkg-deb", "--info", p).CombinedOutput()
	if err != nil {
		t.Fatalf("dpkg-deb --info: %v: %s", err, out)
	}
	for _, want := range []string{"Package: demo", "Version: 1.2.3", "Architecture: amd64"} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("info missing %q:\n%s", want, out)
		}
	}
	contents, err := exec.Command("dpkg-deb", "--contents", p).CombinedOutput()
	if err != nil || !strings.Contains(string(contents), "usr/bin/demo") {
		t.Fatalf("contents: %v: %s", err, contents)
	}
}

func TestXbpsValidatedByXbpsRindex(t *testing.T) {
	if _, err := exec.LookPath("xbps-rindex"); err != nil {
		t.Skip("xbps-rindex not installed")
	}
	p, err := Build("xbps", testInput(t))
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("xbps-rindex", "-a", p).CombinedOutput(); err != nil {
		t.Fatalf("xbps-rindex -a: %v: %s", err, out)
	}
}

func TestRpmBuildWithoutOptionalMetadata(t *testing.T) {
	if _, err := exec.LookPath("rpmbuild"); err != nil {
		t.Skip("rpmbuild not installed")
	}
	in := testInput(t)
	in.Homepage = ""
	in.Maintainer = ""
	in.Description = ""
	if _, err := Build("rpm", in); err != nil {
		t.Fatal(err)
	}
}

func TestRpmValidatedByRpm(t *testing.T) {
	if _, err := exec.LookPath("rpm"); err != nil {
		t.Skip("rpm not installed")
	}
	p, err := Build("rpm", testInput(t))
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("rpm", "-qip", p).Output()
	if err != nil {
		t.Fatalf("rpm -qip: %v", err)
	}
	for _, want := range []string{`(?m)^Name\s*:\s*demo$`, `(?m)^Version\s*:\s*1\.2\.3$`, `(?m)^Architecture\s*:\s*x86_64$`} {
		if !regexp.MustCompile(want).Match(out) {
			t.Fatalf("query missing %q:\n%s", want, out)
		}
	}
}

func TestRpmBuildRealELF(t *testing.T) {
	if _, err := exec.LookPath("rpmbuild"); err != nil {
		t.Skip("rpmbuild not installed")
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go not installed")
	}
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "demo")
	cmd := exec.Command(goBin, "build", "-o", bin, "main.go")
	cmd.Dir = src
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v: %s", err, out)
	}
	in := testInput(t)
	in.BinaryPath = bin
	if _, err := Build("rpm", in); err != nil {
		t.Fatal(err)
	}
}

func TestRPMForeignArchSkips(t *testing.T) {
	if _, err := exec.LookPath("rpmbuild"); err != nil {
		t.Skip("rpmbuild not installed")
	}
	in := testInput(t)
	if in.Arch == "amd64" {
		in.Arch = "arm64"
	} else {
		in.Arch = "amd64"
	}
	_, err := Build("rpm", in)
	var skip *SkipError
	if !errors.As(err, &skip) {
		t.Fatalf("err = %v, want SkipError for a foreign arch", err)
	}
}

func extraTestInput(t *testing.T) Input {
	in := testInput(t)
	in.Extras = []InstallFile{
		{Path: "usr/share/bash-completion/completions/demo", Data: []byte("# bash completion\n"), Mode: 0o644},
		{Path: "usr/share/fish/vendor_completions.d/demo.fish", Data: []byte("# fish completion\n"), Mode: 0o644},
		{Path: "usr/share/zsh/site-functions/_demo", Data: []byte("# zsh completion\n"), Mode: 0o644},
		{Path: "usr/share/man/man1/demo.1", Data: []byte(".TH demo 1\n"), Mode: 0o644},
	}
	return in
}

func debDataNames(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const magic = "!<arch>\n"
	if !strings.HasPrefix(string(b), magic) {
		t.Fatal("not an ar archive")
	}
	rest := b[len(magic):]
	for len(rest) >= 60 {
		name := strings.TrimSpace(string(rest[:16]))
		sizeStr := strings.TrimSpace(string(rest[48:58]))
		var size int
		if _, err := fmt.Sscanf(sizeStr, "%d", &size); err != nil {
			t.Fatalf("bad ar size %q", sizeStr)
		}
		data := rest[60 : 60+size]
		if name == "data.tar.gz" {
			gz, err := gzip.NewReader(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			tr := tar.NewReader(gz)
			var names []string
			for {
				hdr, err := tr.Next()
				if err != nil {
					break
				}
				names = append(names, hdr.Name)
			}
			return names
		}
		rest = rest[60+size:]
		if size%2 == 1 && len(rest) > 0 {
			rest = rest[1:]
		}
	}
	t.Fatal("data.tar.gz not found in deb")
	return nil
}

func TestDebIncludesExtras(t *testing.T) {
	p, err := Build("deb", extraTestInput(t))
	if err != nil {
		t.Fatal(err)
	}
	names := strings.Join(debDataNames(t, p), ",")
	for _, want := range []string{
		"usr/bin/demo",
		"usr/share/bash-completion/completions/demo",
		"usr/share/fish/vendor_completions.d/demo.fish",
		"usr/share/zsh/vendor-completions/_demo",
		"usr/share/man/man1/demo.1",
	} {
		if !strings.Contains(names, want) {
			t.Fatalf("missing %q in deb payload: %s", want, names)
		}
	}
}

func TestXbpsIncludesExtras(t *testing.T) {
	p, err := Build("xbps", extraTestInput(t))
	if err != nil {
		t.Fatal(err)
	}
	names := strings.Join(tarNames(t, p), ",")
	for _, want := range []string{
		"usr/bin/demo",
		"usr/share/bash-completion/completions/demo",
		"usr/share/fish/vendor_completions.d/demo.fish",
		"usr/share/zsh/site-functions/_demo",
		"usr/share/man/man1/demo.1",
	} {
		if !strings.Contains(names, want) {
			t.Fatalf("missing %q in xbps payload: %s", want, names)
		}
	}
	s := string(archiveFile(t, p, "files.plist"))
	if !strings.Contains(s, "usr/share/fish/vendor_completions.d/demo.fish") {
		t.Fatalf("files.plist missing completion:\n%s", s)
	}
}

func TestRpmIncludesExtras(t *testing.T) {
	if _, err := exec.LookPath("rpmbuild"); err != nil {
		t.Skip("rpmbuild not installed")
	}
	p, err := Build("rpm", extraTestInput(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("rpm"); err != nil {
		return
	}
	out, err := exec.Command("rpm", "-qlp", p).Output()
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{
		"/usr/bin/demo",
		"/usr/share/bash-completion/completions/demo",
		"/usr/share/fish/vendor_completions.d/demo.fish",
		"/usr/share/zsh/site-functions/_demo",
		"/usr/share/man/man1/demo.1",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in rpm payload:\n%s", want, s)
		}
	}
}

func TestDiscoverExtras(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "completions"), 0o755)
	os.MkdirAll(filepath.Join(dir, "man"), 0o755)
	os.WriteFile(filepath.Join(dir, "completions", "tool.bash"), []byte("bash"), 0o644)
	os.WriteFile(filepath.Join(dir, "completions", "tool.fish"), []byte("fish"), 0o644)
	os.WriteFile(filepath.Join(dir, "completions", "tool.zsh"), []byte("zsh"), 0o644)
	os.WriteFile(filepath.Join(dir, "man", "tool.1"), []byte("man"), 0o644)
	extras, err := DiscoverExtras(dir, "tool")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, ex := range extras {
		got[ex.Path] = true
	}
	for _, want := range []string{
		"usr/share/bash-completion/completions/tool",
		"usr/share/fish/vendor_completions.d/tool.fish",
		"usr/share/zsh/site-functions/_tool",
		"usr/share/man/man1/tool.1",
	} {
		if !got[want] {
			t.Fatalf("missing %q in %+v", want, extras)
		}
	}
	if extras2, err := DiscoverExtras(dir, "other"); err != nil || len(extras2) != 0 {
		t.Fatalf("other extras = %+v, %v", extras2, err)
	}
}

func TestPackageVersionMapsPrereleases(t *testing.T) {
	cases := map[string]string{
		"1.2.3":         "1.2.3",
		"v1.2.3":        "1.2.3",
		"0.1.3-beta":    "0.1.3~beta",
		"0.1.3-beta.1":  "0.1.3~beta.1",
		"0.1.3-alpha-1": "0.1.3~alpha~1",
		"0.1.3+build.5": "0.1.3",
		"0.1.3-beta+ci": "0.1.3~beta",
	}
	for in, want := range cases {
		if got := PackageVersion(in); got != want {
			t.Fatalf("PackageVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPrereleasePackageVersionsSortBeforeFinal(t *testing.T) {
	in := testInput(t)
	in.Version = "0.1.3-beta.1"
	p, err := Build("deb", in)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(p) != "demo_0.1.3~beta.1_amd64.deb" {
		t.Fatalf("deb path = %s", filepath.Base(p))
	}
	p, err = Build("xbps", in)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(p) != "demo-0.1.3~beta.1_1.x86_64.xbps" {
		t.Fatalf("xbps path = %s", filepath.Base(p))
	}
	if _, err := exec.LookPath("rpmbuild"); err == nil {
		p, err = Build("rpm", in)
		if err != nil {
			t.Fatalf("rpm prerelease: %v", err)
		}
		if filepath.Base(p) != "demo-0.1.3~beta.1-1.x86_64.rpm" {
			t.Fatalf("rpm path = %s", filepath.Base(p))
		}
	}
}

func TestXbpsArchiveIsCompressed(t *testing.T) {
	p, err := Build("xbps", testInput(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	zstd := len(b) >= 4 && b[0] == 0x28 && b[1] == 0xb5 && b[2] == 0x2f && b[3] == 0xfd
	gz := len(b) >= 2 && b[0] == 0x1f && b[1] == 0x8b
	if !zstd && !gz {
		t.Fatalf("xbps archive is not compressed (starts %x)", b[:4])
	}
}

func TestXbpsGoFallbackMatchesSpec(t *testing.T) {
	if _, err := exec.LookPath("xbps-rindex"); err != nil {
		t.Skip("xbps-rindex not installed")
	}
	in := testInput(t)
	in.Homepage = ""
	in.License = ""
	in.Description = ""
	in.Maintainer = ""
	p, err := buildXbpsGo(in)
	if err != nil {
		t.Fatal(err)
	}
	props := string(archiveFile(t, p, "props.plist"))
	for _, bad := range []string{"<string></string>", "<key>state</key>", "<key>homepage</key>"} {
		if strings.Contains(props, bad) {
			t.Fatalf("props.plist must not contain %q:\n%s", bad, props)
		}
	}
	for _, want := range []string{
		"<key>installed_size</key>",
		"<key>version</key>",
		"<string>1.2.3_1</string>",
		"<key>license</key>",
		"<string>Proprietary</string>",
	} {
		if !strings.Contains(props, want) {
			t.Fatalf("props.plist missing %q:\n%s", want, props)
		}
	}
	files := string(archiveFile(t, p, "files.plist"))
	for _, want := range []string{
		"<key>dirs</key>",
		"<string>/usr</string>",
		"<string>/usr/bin</string>",
		"<string>/usr/bin/demo</string>",
		"<key>size</key>",
	} {
		if !strings.Contains(files, want) {
			t.Fatalf("files.plist missing %q:\n%s", want, files)
		}
	}
	if out, err := exec.Command("xbps-rindex", "-a", p).CombinedOutput(); err != nil {
		t.Fatalf("xbps-rindex rejected the Go-built package: %v: %s", err, out)
	}
}

func TestXbpsEscapesXML(t *testing.T) {
	in := testInput(t)
	in.Maintainer = "A & B <a@b.c>"
	p, err := buildXbpsGo(in)
	if err != nil {
		t.Fatal(err)
	}
	props := string(archiveFile(t, p, "props.plist"))
	if !strings.Contains(props, "A &amp; B &lt;a@b.c&gt;") {
		t.Fatalf("maintainer not escaped:\n%s", props)
	}
}
