package pkgbuild

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// buildRPM renders a spec around the prebuilt binary and calls rpmbuild.
func buildRPM(in Input) (string, error) {
	if !hasTool("rpmbuild") {
		return "", fmt.Errorf("rpm: rpmbuild not found")
	}
	arch, err := Arch("rpm", in.Arch)
	if err != nil {
		return "", err
	}
	if host := rpmArch[runtime.GOARCH]; host != "" && arch != host {
		return "", &SkipError{Reason: fmt.Sprintf("rpm for %s needs an %s host; run attach there", arch, arch)}
	}
	top, err := os.MkdirTemp("", "ship-rpm-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(top)
	for _, d := range []string{"SPECS", "BUILD", "RPMS", "SOURCES", "SRPMS", "BUILDROOT"} {
		if err := os.MkdirAll(filepath.Join(top, d), 0o755); err != nil {
			return "", err
		}
	}
	desc := in.description()
	url := ""
	if in.Homepage != "" {
		url = "URL: " + in.Homepage + "\n"
	}
	var installExtras, fileList strings.Builder
	for i, ex := range in.Extras {
		rel := strings.TrimPrefix(filepath.ToSlash(ex.Path), "/")
		mode := ex.Mode
		if mode == 0 {
			mode = 0o644
		}
		src := filepath.Join(top, "EXTRAS", fmt.Sprintf("%d-%s", i, filepath.Base(rel)))
		if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(src, ex.Data, 0o644); err != nil {
			return "", err
		}
		fmt.Fprintf(&installExtras, "install -D -m %04o \"%s\" %%{buildroot}/%s\n", mode, src, rel)
		if ex.Config {
			fmt.Fprintf(&fileList, "%%config(noreplace) /%s\n", rel)
		} else {
			fmt.Fprintf(&fileList, "/%s\n", rel)
		}
	}
	var scriptlets strings.Builder
	rpmScripts := []struct {
		section string
		data    []byte
	}{
		{"%pre", scriptWithAccount(in.User, in.Group, in.Scripts.Pre, false)},
		{"%post", in.Scripts.Post},
		{"%preun", in.Scripts.Preun},
		{"%postun", in.Scripts.Postun},
	}
	for _, sc := range rpmScripts {
		if len(sc.data) == 0 {
			continue
		}
		body := strings.ReplaceAll(string(sc.data), "%", "%%")
		if !strings.HasSuffix(body, "\n") {
			body += "\n"
		}
		fmt.Fprintf(&scriptlets, "\n%s\n%s", sc.section, body)
	}
	spec := fmt.Sprintf(`Name: %s
Version: %s
Release: 1
Summary: %s
License: %s
%sBuildArch: %s

%%description
%s

%%install
mkdir -p %%{buildroot}/usr/bin
install -m 0755 %s %%{buildroot}/usr/bin/%s
%s%s
%%files
/usr/bin/%s
%s`, in.Name, in.Version, desc, in.license(), url, arch, desc, in.BinaryPath, in.Name, installExtras.String(), scriptlets.String(), in.Name, fileList.String())
	specPath := filepath.Join(top, "SPECS", in.Name+".spec")
	if err := os.WriteFile(specPath, []byte(spec), 0o644); err != nil {
		return "", err
	}
	// The binary is shipped as built: skip rpm's post-install brp scripts
	// (strip, debuginfo), which on Void point at xbps-src wrapper paths that
	// only exist inside an xbps-src build and fail otherwise.
	cmd := exec.Command("rpmbuild", "-bb", "--target", arch,
		"--define", "_topdir "+top,
		"--define", "__os_install_post %{nil}",
		"--define", "debug_package %{nil}",
		specPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("rpmbuild: %v: %s", err, out)
	}
	matches, _ := filepath.Glob(filepath.Join(top, "RPMS", "*", "*.rpm"))
	if len(matches) == 0 {
		return "", fmt.Errorf("rpmbuild produced no rpm")
	}
	src, err := os.Open(matches[0])
	if err != nil {
		return "", err
	}
	defer src.Close()
	dest := filepath.Join(in.OutDir, filepath.Base(matches[0]))
	dst, err := os.Create(dest)
	if err != nil {
		return "", err
	}
	defer dst.Close()
	if _, err := dst.ReadFrom(src); err != nil {
		return "", err
	}
	return dest, nil
}
