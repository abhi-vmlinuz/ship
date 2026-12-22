package adapter

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode())
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRustDetect(t *testing.T) {
	d, a, ok := Detect("testdata/rustproj")
	if !ok || a.Name() != "rust" {
		t.Fatalf("ok=%v a=%v", ok, a)
	}
	if d.VersionSources[0].Path != "Cargo.toml" {
		t.Fatalf("sources = %+v", d.VersionSources)
	}
}

func TestRustTripleMapping(t *testing.T) {
	if got := rustTriple(Target{OS: "linux", Arch: "arm64"}); got != "aarch64-unknown-linux-gnu" {
		t.Fatalf("triple = %q", got)
	}
	if got := rustTriple(Target{OS: "linux", Arch: "amd64"}); got != "x86_64-unknown-linux-gnu" {
		t.Fatalf("triple = %q", got)
	}
}

func TestRustBuildHost(t *testing.T) {
	if _, err := exec.LookPath("cargo"); err != nil {
		t.Skip("cargo not installed")
	}
	dir := t.TempDir()
	copyDir(t, "testdata/rustproj", dir)
	p := config.Project{Name: "rustproj", Path: dir}
	a, _ := Get("rust")
	arts, err := a.Build(context.Background(), BuildRequest{
		Project: p, Target: hostTarget(), Version: "0.1.0", OutDir: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(arts[0].Path); err != nil {
		t.Fatal(err)
	}
}

func TestRustCrossLinkerAutoEnv(t *testing.T) {
	dir := t.TempDir()
	linker := filepath.Join(dir, "aarch64-linux-gnu-gcc")
	if err := os.WriteFile(linker, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("CARGO_TARGET_AARCH64_UNKNOWN_LINUX_GNU_LINKER", "")
	t.Setenv("CC_aarch64_unknown_linux_gnu", "")
	t.Setenv("CC_aarch64-unknown-linux-gnu", "")
	arm := Target{OS: "linux", Arch: "arm64"}
	if got := findRustCrossLinker(arm); got != linker {
		t.Fatalf("linker = %q, want %q", got, linker)
	}
	env := strings.Join(rustBuildEnv(arm), "\n")
	for _, want := range []string{
		"CARGO_TARGET_AARCH64_UNKNOWN_LINUX_GNU_LINKER=" + linker,
		"CC_aarch64_unknown_linux_gnu=" + linker,
	} {
		if !strings.Contains(env, want) {
			t.Fatalf("missing %q in env", want)
		}
	}
}

func TestRustBuildEnvKeepsExplicitLinker(t *testing.T) {
	arm := Target{OS: "linux", Arch: "arm64"}
	t.Setenv("CARGO_TARGET_AARCH64_UNKNOWN_LINUX_GNU_LINKER", "/custom/linker")
	if got := findRustCrossLinker(arm); got != "/custom/linker" {
		t.Fatalf("linker = %q", got)
	}
}

func TestRustValidateTargetRequiresCrossLinker(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("rustc", "#!/bin/sh\necho 'host: x86_64-unknown-linux-gnu'\n")
	write("rustup", "#!/bin/sh\necho aarch64-unknown-linux-gnu\n")
	t.Setenv("PATH", dir)
	t.Setenv("CARGO_TARGET_AARCH64_UNKNOWN_LINUX_GNU_LINKER", "")
	err := rustAdapter{}.ValidateTarget(Target{OS: "linux", Arch: "arm64"})
	if err == nil || !strings.Contains(err.Error(), "cross linker") {
		t.Fatalf("err = %v", err)
	}
}
