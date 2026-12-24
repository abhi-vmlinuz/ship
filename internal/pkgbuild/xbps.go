package pkgbuild

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Same header xbps-create writes.
const plistHead = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple Computer//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
`

// xbpsFile is one packaged file: path relative to / without a leading slash.
type xbpsFile struct {
	rel  string
	data []byte
	mode int64
	conf bool
}

func xbpsPayload(in Input) ([]xbpsFile, error) {
	bin, err := os.ReadFile(in.BinaryPath)
	if err != nil {
		return nil, err
	}
	files := []xbpsFile{{rel: "usr/bin/" + in.Name, data: bin, mode: 0o755}}
	for _, ex := range in.Extras {
		mode := ex.Mode
		if mode == 0 {
			mode = 0o644
		}
		files = append(files, xbpsFile{
			rel:  strings.TrimPrefix(filepath.ToSlash(ex.Path), "/"),
			data: ex.Data,
			mode: mode,
			conf: ex.Config,
		})
	}
	return files, nil
}

// buildXbps writes a Void Linux binary package. It uses xbps-create when
// available (Void) and otherwise writes the same format itself: a compressed
// tar with props.plist and files.plist following xbps-create's output.
func buildXbps(in Input) (string, error) {
	if hasTool("xbps-create") {
		return buildXbpsCreate(in)
	}
	return buildXbpsGo(in)
}

// buildXbpsCreate stages the files in a DESTDIR and lets Void's own tool
// generate the archive, metadata and compression.
func buildXbpsCreate(in Input) (string, error) {
	arch, err := Arch("xbps", in.Arch)
	if err != nil {
		return "", err
	}
	payload, err := xbpsPayload(in)
	if err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp("", "ship-xbps-stage-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	for _, f := range payload {
		dst := filepath.Join(stage, f.rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(dst, f.data, os.FileMode(f.mode)); err != nil {
			return "", err
		}
	}
	if install := scriptWithAccount(in.User, in.Group, in.Scripts.Install, true); len(install) > 0 {
		if err := os.WriteFile(filepath.Join(stage, "INSTALL"), install, 0o755); err != nil {
			return "", err
		}
	}
	if len(in.Scripts.Remove) > 0 {
		if err := os.WriteFile(filepath.Join(stage, "REMOVE"), in.Scripts.Remove, 0o755); err != nil {
			return "", err
		}
	}

	pkgver := fmt.Sprintf("%s-%s_1", in.Name, in.Version)
	desc := in.description()
	if r := []rune(desc); len(r) > 80 {
		desc = string(r[:80])
	}
	args := []string{"-q", "-A", arch, "-n", pkgver, "-s", desc, "-l", in.license(), "-m", in.maintainer()}
	if in.Homepage != "" {
		args = append(args, "-H", in.Homepage)
	}
	var confs []string
	for _, f := range payload {
		if f.conf {
			confs = append(confs, "/"+f.rel)
		}
	}
	if len(confs) > 0 {
		args = append(args, "-F", strings.Join(confs, " "))
	}
	args = append(args, stage)

	// xbps-create writes the package into its working directory.
	outDir, err := os.MkdirTemp("", "ship-xbps-out-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(outDir)
	cmd := exec.Command("xbps-create", args...)
	cmd.Dir = outDir
	if outb, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("xbps-create: %v: %s", err, outb)
	}
	matches, _ := filepath.Glob(filepath.Join(outDir, "*.xbps"))
	if len(matches) == 0 {
		return "", fmt.Errorf("xbps-create produced no package")
	}
	dest := filepath.Join(in.OutDir, filepath.Base(matches[0]))
	b, err := os.ReadFile(matches[0])
	if err != nil {
		return "", err
	}
	return dest, os.WriteFile(dest, b, 0o644)
}

// buildXbpsGo builds the same package in pure Go, for machines without
// xbps-create (e.g. Fedora). It matches xbps-create's plist layout.
func buildXbpsGo(in Input) (string, error) {
	arch, err := Arch("xbps", in.Arch)
	if err != nil {
		return "", err
	}
	payload, err := xbpsPayload(in)
	if err != nil {
		return "", err
	}
	pkgver := fmt.Sprintf("%s-%s_1", in.Name, in.Version)
	props := xbpsPropsXML(in, arch, pkgver, payload)
	files := xbpsFilesXML(payload)
	dest := filepath.Join(in.OutDir, pkgver+"."+arch+".xbps")
	return dest, writeCompressedTar(dest, xbpsTarFiles(in, payload, props, files))
}

func xbpsTarFiles(in Input, payload []xbpsFile, props, files string) []tarFile {
	var out []tarFile
	if install := scriptWithAccount(in.User, in.Group, in.Scripts.Install, true); len(install) > 0 {
		out = append(out, tarFile{Name: "./INSTALL", Data: install, Mode: 0o755})
	}
	if len(in.Scripts.Remove) > 0 {
		out = append(out, tarFile{Name: "./REMOVE", Data: in.Scripts.Remove, Mode: 0o755})
	}
	out = append(out,
		tarFile{Name: "./props.plist", Data: []byte(props), Mode: 0o644},
		tarFile{Name: "./files.plist", Data: []byte(files), Mode: 0o644},
	)
	for _, f := range payload {
		out = append(out, tarFile{Name: "./" + f.rel, Data: f.data, Mode: f.mode})
	}
	return out
}

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&apos;").Replace(s)
}

// xbpsPropsXML mirrors xbps-create's props.plist: no state key, installed_size
// as an integer, and optional keys only when they have a value (an empty
// <string></string> makes Void's proplib parser reject the package).
func xbpsPropsXML(in Input, arch, pkgver string, payload []xbpsFile) string {
	var b strings.Builder
	var confs []string
	installed := 0
	for _, f := range payload {
		if f.conf {
			confs = append(confs, "/"+f.rel)
		}
		installed += len(f.data)
	}
	b.WriteString(plistHead)
	b.WriteString("<dict>\n")
	fmt.Fprintf(&b, "\t<key>architecture</key>\n\t<string>%s</string>\n", xmlEscape(arch))
	if len(confs) > 0 {
		b.WriteString("\t<key>conf_files</key>\n\t<array>\n")
		for _, c := range confs {
			fmt.Fprintf(&b, "\t\t<string>%s</string>\n", xmlEscape(c))
		}
		b.WriteString("\t</array>\n")
	}
	if in.Homepage != "" {
		fmt.Fprintf(&b, "\t<key>homepage</key>\n\t<string>%s</string>\n", xmlEscape(in.Homepage))
	}
	fmt.Fprintf(&b, "\t<key>installed_size</key>\n\t<integer>%d</integer>\n", installed)
	fmt.Fprintf(&b, "\t<key>license</key>\n\t<string>%s</string>\n", xmlEscape(in.license()))
	fmt.Fprintf(&b, "\t<key>maintainer</key>\n\t<string>%s</string>\n", xmlEscape(in.maintainer()))
	fmt.Fprintf(&b, "\t<key>pkgname</key>\n\t<string>%s</string>\n", xmlEscape(in.Name))
	fmt.Fprintf(&b, "\t<key>pkgver</key>\n\t<string>%s</string>\n", xmlEscape(pkgver))
	fmt.Fprintf(&b, "\t<key>short_desc</key>\n\t<string>%s</string>\n", xmlEscape(in.description()))
	fmt.Fprintf(&b, "\t<key>version</key>\n\t<string>%s</string>\n", xmlEscape(in.Version+"_1"))
	b.WriteString("</dict>\n</plist>\n")
	return b.String()
}

// xbpsFilesXML mirrors xbench files.plist: conf_files, dirs, and files with
// absolute paths, sha256 and size, each sorted.
func xbpsFilesXML(payload []xbpsFile) string {
	var b strings.Builder
	b.WriteString(plistHead)
	b.WriteString("<dict>\n")

	var confs []xbpsFile
	for _, f := range payload {
		if f.conf {
			confs = append(confs, f)
		}
	}
	entries := func(list []xbpsFile) {
		for _, f := range list {
			sum := sha256.Sum256(f.data)
			fmt.Fprintf(&b, "\t\t<dict>\n\t\t\t<key>file</key>\n\t\t\t<string>/%s</string>\n\t\t\t<key>sha256</key>\n\t\t\t<string>%x</string>\n\t\t\t<key>size</key>\n\t\t\t<integer>%d</integer>\n\t\t</dict>\n", xmlEscape(f.rel), sum, len(f.data))
		}
	}
	if len(confs) > 0 {
		sort.Slice(confs, func(i, j int) bool { return confs[i].rel < confs[j].rel })
		b.WriteString("\t<key>conf_files</key>\n\t<array>\n")
		entries(confs)
		b.WriteString("\t</array>\n")
	}

	dirSet := map[string]bool{}
	for _, f := range payload {
		parts := strings.Split(f.rel, "/")
		for i := 1; i < len(parts); i++ {
			dirSet["/"+strings.Join(parts[:i], "/")] = true
		}
	}
	var dirs []string
	for d := range dirSet {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	b.WriteString("\t<key>dirs</key>\n\t<array>\n")
	for _, d := range dirs {
		fmt.Fprintf(&b, "\t\t<dict>\n\t\t\t<key>file</key>\n\t\t\t<string>%s</string>\n\t\t</dict>\n", xmlEscape(d))
	}
	b.WriteString("\t</array>\n")

	reg := make([]xbpsFile, 0, len(payload))
	for _, f := range payload {
		if !f.conf {
			reg = append(reg, f)
		}
	}
	sort.Slice(reg, func(i, j int) bool { return reg[i].rel < reg[j].rel })
	b.WriteString("\t<key>files</key>\n\t<array>\n")
	entries(reg)
	b.WriteString("\t</array>\n</dict>\n</plist>\n")
	return b.String()
}

// writeCompressedTar writes the tar compressed with zstd when the binary is
// available, else gzip. xbps reads both (xbps-create -Z supports either).
func writeCompressedTar(dest string, files []tarFile) error {
	var raw bytes.Buffer
	if err := tarInto(&raw, files); err != nil {
		return err
	}
	if hasTool("zstd") {
		cmd := exec.Command("zstd", "-q", "-c")
		cmd.Stdin = bytes.NewReader(raw.Bytes())
		out, err := cmd.Output()
		if err != nil {
			return fmt.Errorf("zstd: %w", err)
		}
		return os.WriteFile(dest, out, 0o644)
	}
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	if _, err := zw.Write(raw.Bytes()); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return os.WriteFile(dest, gz.Bytes(), 0o644)
}
