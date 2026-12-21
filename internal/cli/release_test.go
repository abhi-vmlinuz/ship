package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/adapter"
	"github.com/abhi-vmlinuz/ship/internal/config"
	"github.com/abhi-vmlinuz/ship/internal/pipeline"
	"github.com/abhi-vmlinuz/ship/internal/provider"
)

func initRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run(t, dir, "git", "init", "-q")
	run(t, dir, "git", "config", "user.email", "t@example.com")
	run(t, dir, "git", "config", "user.name", "t")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o644)
	run(t, dir, "git", "add", "-A")
	run(t, dir, "git", "commit", "-q", "-m", "init")
	return dir
}

func TestPreflightRefusesDirtyTree(t *testing.T) {
	repo := initRepo(t)
	os.WriteFile(filepath.Join(repo, "a.txt"), []byte("changed"), 0o644)
	rc := &pipeline.Context{Project: config.Project{Path: repo, Name: "x"}, Tag: "v1.0.0"}
	err := pipeline.PreflightStep().Run(context.Background(), rc)
	if err == nil || !strings.Contains(err.Error(), "dirty") {
		t.Fatalf("err = %v", err)
	}
}

func TestPreflightRefusesExistingTag(t *testing.T) {
	repo := initRepo(t)
	run(t, repo, "git", "tag", "v1.0.0")
	rc := &pipeline.Context{Project: config.Project{Path: repo, Name: "x"}, Tag: "v1.0.0"}
	if err := pipeline.PreflightStep().Run(context.Background(), rc); err == nil {
		t.Fatal("want error")
	}
}

func TestPreflightRefusesDetachedHead(t *testing.T) {
	repo := initRepo(t)
	run(t, repo, "git", "checkout", "--detach")
	rc := &pipeline.Context{Project: config.Project{Path: repo, Name: "x"}, Tag: "v1.0.0"}
	if err := pipeline.PreflightStep().Run(context.Background(), rc); err == nil {
		t.Fatal("want error")
	}
}

type existingRelease struct{ provider.Provider }

func (existingRelease) AuthStatus(context.Context) error { return nil }

func (existingRelease) ReleaseExists(context.Context, string, string, string) (bool, error) {
	return true, nil
}

func TestPreflightRefusesExistingRelease(t *testing.T) {
	repo := initRepo(t)
	rc := &pipeline.Context{Project: config.Project{Path: repo, Name: "x"}, Tag: "v1.0.0", Provider: existingRelease{}}
	if err := pipeline.PreflightStep().Run(context.Background(), rc); err == nil {
		t.Fatal("want error")
	}
}

func TestBumpStepEditsVersionFiles(t *testing.T) {
	repo := initRepo(t)
	os.WriteFile(filepath.Join(repo, "v.go"), []byte("const Version = \"0.1.0\"\n"), 0o644)
	run(t, repo, "git", "add", "-A")
	run(t, repo, "git", "commit", "-q", "-m", "v")
	rc := &pipeline.Context{
		Project: config.Project{Path: repo, Version: config.ProjectVersion{Files: []config.VersionFile{{Path: "v.go", Pattern: `const Version = "{{version}}"`}}}},
		Version: "0.2.0", Tag: "v0.2.0",
	}
	if err := pipeline.BumpStep().Run(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(repo, "v.go"))
	if string(b) != "const Version = \"0.2.0\"\n" {
		t.Fatalf("got %q", b)
	}
}

func tarNames(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	var names []string
	for {
		h, err := tr.Next()
		if err != nil {
			break
		}
		names = append(names, h.Name)
	}
	return names
}

func TestPackageStepUsesArchiveLayout(t *testing.T) {
	repo := t.TempDir()
	os.MkdirAll(filepath.Join(repo, "man"), 0o755)
	os.WriteFile(filepath.Join(repo, "man", "x.1"), []byte("man"), 0o644)
	bin := filepath.Join(t.TempDir(), "x")
	os.WriteFile(bin, []byte("bin"), 0o755)
	work := t.TempDir()
	rc := &pipeline.Context{
		Project:   config.Project{Name: "x", Path: repo, Payload: config.ProjectPayload{Files: []string{"man/x.1"}}},
		Version:   "0.2.0",
		Targets:   []adapter.Target{{OS: "linux", Arch: "amd64"}},
		Artifacts: map[string][]adapter.Artifact{"linux/amd64": {{Path: bin, Name: "x"}}},
		WorkDir:   work,
	}
	if err := pipeline.PackageStep().Run(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(work, "x_0.2.0_linux_amd64.tar.gz")
	if len(rc.Assets) != 1 || rc.Assets[0] != want {
		t.Fatalf("assets = %v", rc.Assets)
	}
	got := tarNames(t, want)
	wantNames := []string{"x_0.2.0_linux_amd64/", "x_0.2.0_linux_amd64/man/x.1", "x_0.2.0_linux_amd64/x"}
	if !reflect.DeepEqual(got, wantNames) {
		t.Fatalf("names = %v", got)
	}
}

func TestPackageStepPerBin(t *testing.T) {
	repo := t.TempDir()
	work := t.TempDir()
	binDir := t.TempDir()
	os.WriteFile(filepath.Join(binDir, "x"), []byte("x"), 0o755)
	os.WriteFile(filepath.Join(binDir, "y"), []byte("y"), 0o755)
	rc := &pipeline.Context{
		Project:   config.Project{Name: "p", Path: repo, Build: config.ProjectBuild{Asset: "per-bin"}},
		Version:   "0.2.0",
		Targets:   []adapter.Target{{OS: "linux", Arch: "amd64"}},
		Artifacts: map[string][]adapter.Artifact{"linux/amd64": {{Path: filepath.Join(binDir, "x"), Name: "x"}, {Path: filepath.Join(binDir, "y"), Name: "y"}}},
		WorkDir:   work,
	}
	if err := pipeline.PackageStep().Run(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	if len(rc.Assets) != 2 || !strings.HasSuffix(rc.Assets[0], "x_0.2.0_linux_amd64.tar.gz") || !strings.HasSuffix(rc.Assets[1], "y_0.2.0_linux_amd64.tar.gz") {
		t.Fatalf("assets = %v", rc.Assets)
	}
}

func TestDryRunDoesNotLeakBuildEnv(t *testing.T) {
	var log bytes.Buffer
	rc := &pipeline.Context{
		Project: config.Project{Name: "x", Build: config.ProjectBuild{Adapter: "go", Bins: []string{"x=."}, Env: []string{"TOKEN=s3cret"}}},
		Targets: []adapter.Target{{OS: "linux", Arch: "amd64"}},
		DryRun:  true, Log: &log,
	}
	if err := pipeline.BuildStep().Run(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(log.String(), "s3cret") {
		t.Fatalf("leaked env: %s", log.String())
	}
}

func TestPackageStepBuildsDeb(t *testing.T) {
	work := t.TempDir()
	bin := filepath.Join(t.TempDir(), "x")
	os.WriteFile(bin, []byte("bin"), 0o755)
	rc := &pipeline.Context{
		Project:   config.Project{Name: "x", Path: t.TempDir(), Package: config.ProjectPackage{Formats: []string{"deb"}}},
		Version:   "0.2.0",
		Targets:   []adapter.Target{{OS: "linux", Arch: "amd64"}},
		Artifacts: map[string][]adapter.Artifact{"linux/amd64": {{Path: bin, Name: "x"}}},
		WorkDir:   work,
	}
	if err := pipeline.PackageStep().Run(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, a := range rc.Assets {
		if strings.HasSuffix(a, "x_0.2.0_amd64.deb") {
			found = true
		}
	}
	if !found {
		t.Fatalf("assets = %v", rc.Assets)
	}
}

func TestPreflightRejectsUnknownFormat(t *testing.T) {
	repo := initRepo(t)
	key := filepath.Join(t.TempDir(), "minisign.key")
	os.WriteFile(key, []byte("k"), 0o600)
	rc := &pipeline.Context{Project: config.Project{Path: repo, Build: config.ProjectBuild{Adapter: "go"}, Sign: config.ProjectSign{Key: key}}, Tag: "v9.9.9", Formats: []string{"msi"}}
	err := pipeline.PreflightStep().Run(context.Background(), rc)
	if err == nil || !strings.Contains(err.Error(), "msi") {
		t.Fatalf("err = %v", err)
	}
}

func TestPackageStepSkipsForeignRPM(t *testing.T) {
	if _, err := exec.LookPath("rpmbuild"); err != nil {
		t.Skip("rpmbuild not installed")
	}
	foreign := "arm64"
	if runtime.GOARCH == "arm64" {
		foreign = "amd64"
	}
	work := t.TempDir()
	bin := filepath.Join(t.TempDir(), "x")
	os.WriteFile(bin, []byte("bin"), 0o755)
	var log strings.Builder
	rc := &pipeline.Context{
		Project:   config.Project{Name: "x", Path: t.TempDir(), Package: config.ProjectPackage{Formats: []string{"rpm"}}},
		Version:   "0.2.0",
		Targets:   []adapter.Target{{OS: "linux", Arch: foreign}},
		Artifacts: map[string][]adapter.Artifact{"linux/" + foreign: {{Path: bin, Name: "x"}}},
		WorkDir:   work,
		Log:       &log,
	}
	if err := pipeline.PackageStep().Run(context.Background(), rc); err != nil {
		t.Fatalf("package step failed instead of skipping: %v", err)
	}
	if len(rc.Assets) != 1 {
		t.Fatalf("assets = %v", rc.Assets) // only the tarball
	}
	if !strings.Contains(log.String(), "skipped rpm") {
		t.Fatalf("log = %q", log.String())
	}
}

func TestPreflightRetagAllowsExistingTag(t *testing.T) {
	repo := initRepo(t)
	run(t, repo, "git", "tag", "v1.0.0")
	key := filepath.Join(t.TempDir(), "minisign.key")
	if err := os.WriteFile(key, []byte("k"), 0o600); err != nil {
		t.Fatal(err)
	}
	rc := &pipeline.Context{
		Project: config.Project{Path: repo, Name: "x"}, Tag: "v1.0.0", Retag: true,
		Global: config.Global{Sign: config.SignConfig{Key: key}},
	}
	if err := pipeline.PreflightStep().Run(context.Background(), rc); err != nil {
		t.Fatalf("retag preflight: %v", err)
	}
	rc.Provider = existingRelease{}
	if err := pipeline.PreflightStep().Run(context.Background(), rc); err != nil {
		t.Fatalf("retag preflight with existing release: %v", err)
	}
}

func TestTagStepRetagMovesAndForcePushesTag(t *testing.T) {
	repo := initRepo(t)
	remote := t.TempDir()
	run(t, remote, "git", "init", "--bare", "-q")
	run(t, repo, "git", "remote", "add", "origin", remote)
	run(t, repo, "git", "tag", "v1.0.0")
	run(t, repo, "git", "push", "-q", "-u", "origin", "HEAD")
	run(t, repo, "git", "push", "-q", "origin", "v1.0.0")
	os.WriteFile(filepath.Join(repo, "a.txt"), []byte("b"), 0o644)
	run(t, repo, "git", "add", "-A")
	run(t, repo, "git", "commit", "-q", "-m", "second")
	rc := &pipeline.Context{Project: config.Project{Path: repo, Forge: "github"}, Tag: "v1.0.0", Retag: true}
	if err := pipeline.TagStep().Run(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	head := strings.TrimSpace(gitOut(t, repo, "rev-parse", "HEAD"))
	if got := strings.TrimSpace(gitOut(t, repo, "rev-parse", "v1.0.0^{commit}")); got != head {
		t.Fatalf("local tag = %s, want %s", got, head)
	}
	if got := strings.TrimSpace(gitOut(t, remote, "rev-parse", "v1.0.0^{commit}")); got != head {
		t.Fatalf("remote tag = %s, want %s", got, head)
	}
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return string(out)
}
