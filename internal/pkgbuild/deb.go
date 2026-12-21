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

	controlTar, err := tarGz([]tarFile{{Name: "./control", Data: control.Bytes(), Mode: 0o644}})
	if err != nil {
		return "", err
	}
	dataFiles := []tarFile{{Name: "./usr/bin/" + in.Name, Data: bin, Mode: 0o755}}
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
		dataFiles = append(dataFiles, tarFile{Name: "./" + path, Data: ex.Data, Mode: mode})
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
