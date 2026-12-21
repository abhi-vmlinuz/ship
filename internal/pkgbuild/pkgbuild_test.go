package pkgbuild

import (
	"archive/tar"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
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

func tarNames(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	tr := tar.NewReader(f)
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
	f, _ := os.Open(p)
	defer f.Close()
	tr := tar.NewReader(f)
	for {
		hdr, err := tr.Next()
		if err != nil {
			break
		}
		if hdr.Name == "props.plist" {
			buf := make([]byte, hdr.Size)
			tr.Read(buf)
			s := string(buf)
			for _, want := range []string{"demo-1.2.3_1", "x86_64", "Me <me@example.com>"} {
				if !strings.Contains(s, want) {
					t.Fatalf("props missing %q:\n%s", want, s)
				}
			}
			return
		}
	}
	t.Fatal("props.plist not found")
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
	for _, want := range []string{"Name        : demo", "Version     : 1.2.3", "Architecture: x86_64"} {
		if !strings.Contains(string(out), want) {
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
