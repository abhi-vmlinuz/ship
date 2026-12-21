package pkgbuild

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
)

const plistHead = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
`

// buildXbps writes a Void Linux binary package: metadata plists plus payload.
func buildXbps(in Input) (string, error) {
	arch, err := Arch("xbps", in.Arch)
	if err != nil {
		return "", err
	}
	bin, err := os.ReadFile(in.BinaryPath)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(bin)
	pkgver := fmt.Sprintf("%s-%s_1", in.Name, in.Version)

	props := plistHead + `<dict>
	<key>architecture</key>
	<string>` + arch + `</string>
	<key>homepage</key>
	<string>` + in.Homepage + `</string>
	<key>license</key>
	<string>` + in.license() + `</string>
	<key>maintainer</key>
	<string>` + in.maintainer() + `</string>
	<key>pkgname</key>
	<string>` + in.Name + `</string>
	<key>pkgver</key>
	<string>` + pkgver + `</string>
	<key>short_desc</key>
	<string>` + in.description() + `</string>
	<key>state</key>
	<string>installed</string>
</dict>
</plist>
`
	files := plistHead + `<dict>
	<key>conf_files</key>
	<array></array>
	<key>files</key>
	<array>
		<dict>
			<key>file</key>
			<string>usr/bin/` + in.Name + `</string>
			<key>sha256</key>
			<string>` + fmt.Sprintf("%x", sum) + `</string>
		</dict>
	</array>
</dict>
</plist>
`
	dest := filepath.Join(in.OutDir, fmt.Sprintf("%s-%s_1.%s.xbps", in.Name, in.Version, arch))
	err = tarTo(dest, []tarFile{
		{Name: "props.plist", Data: []byte(props), Mode: 0o644},
		{Name: "files.plist", Data: []byte(files), Mode: 0o644},
		{Name: "usr/bin/" + in.Name, Data: bin, Mode: 0o755},
	})
	return dest, err
}
