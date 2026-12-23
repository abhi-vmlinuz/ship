package pkgbuild

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// arWriter writes the Unix ar format dpkg uses.
type arWriter struct{ w io.Writer }

func newAr(w io.Writer) (*arWriter, error) {
	if _, err := io.WriteString(w, "!<arch>\n"); err != nil {
		return nil, err
	}
	return &arWriter{w}, nil
}

func (a *arWriter) add(name string, data []byte) error {
	hdr := fmt.Sprintf("%-16s%-12d%-6d%-6d%-8o%-10d`\n", name, time.Now().Unix(), 0, 0, 0o100644, len(data))
	if _, err := io.WriteString(a.w, hdr); err != nil {
		return err
	}
	if _, err := a.w.Write(data); err != nil {
		return err
	}
	if len(data)%2 == 1 {
		_, err := io.WriteString(a.w, "\n")
		return err
	}
	return nil
}

func buildDeb(in Input) (string, error) {
	arch, err := Arch("deb", in.Arch)
	if err != nil {
		return "", err
	}
	bin, err := os.ReadFile(in.BinaryPath)
	if err != nil {
		return "", err
	}

	var control bytes.Buffer
	fmt.Fprintf(&control, "Package: %s\nVersion: %s\nArchitecture: %s\nMaintainer: %s\nSection: utils\nPriority: optional\nDescription: %s\n",
		in.Name, in.Version, arch, in.maintainer(), in.description())
	if in.Homepage != "" {
		fmt.Fprintf(&control, "Homepage: %s\n", in.Homepage)
	}

	var dataFiles []tarFile
	dataFiles = append(dataFiles, tarFile{Name: "./usr/bin/" + in.Name, Data: bin, Mode: 0o755})
	var confs []string
	for _, ex := range in.Extras {
		path := strings.TrimPrefix(filepath.ToSlash(ex.Path), "/")
		// Debian zsh loads vendor completions from vendor-completions.
		if strings.HasPrefix(path, "usr/share/zsh/site-functions/") {
			path = "usr/share/zsh/vendor-completions/" + strings.TrimPrefix(path, "usr/share/zsh/site-functions/")
		}
		mode := ex.Mode
		if mode == 0 {
			mode = 0o644
		}
		if ex.Config {
			confs = append(confs, path)
		}
		dataFiles = append(dataFiles, tarFile{Name: "./" + path, Data: ex.Data, Mode: mode})
	}

	controlFiles := []tarFile{{Name: "./control", Data: control.Bytes(), Mode: 0o644}}
	if len(confs) > 0 {
		var b strings.Builder
		for _, p := range confs {
			fmt.Fprintf(&b, "/%s\n", p)
		}
		controlFiles = append(controlFiles, tarFile{Name: "./conffiles", Data: []byte(b.String()), Mode: 0o644})
	}
	scripts := []struct {
		name string
		data []byte
	}{
		{"preinst", scriptWithAccount(in.User, in.Group, in.Scripts.Preinst, true)},
		{"postinst", in.Scripts.Postinst},
		{"prerm", in.Scripts.Prerm},
		{"postrm", in.Scripts.Postrm},
	}
	for _, sc := range scripts {
		if len(sc.data) == 0 {
			continue
		}
		controlFiles = append(controlFiles, tarFile{Name: "./" + sc.name, Data: sc.data, Mode: 0o755})
	}
	controlTar, err := tarGz(controlFiles)
	if err != nil {
		return "", err
	}
	dataTar, err := tarGz(dataFiles)
	if err != nil {
		return "", err
	}

	dest := filepath.Join(in.OutDir, fmt.Sprintf("%s_%s_%s.deb", in.Name, in.Version, arch))
	f, err := os.Create(dest)
	if err != nil {
		return "", err
	}
	defer f.Close()
	ar, err := newAr(f)
	if err != nil {
		return "", err
	}
	for _, member := range []struct {
		name string
		data []byte
	}{
		{"debian-binary", []byte("2.0\n")},
		{"control.tar.gz", controlTar},
		{"data.tar.gz", dataTar},
	} {
		if err := ar.add(member.name, member.data); err != nil {
			return "", err
		}
	}
	return dest, nil
}
