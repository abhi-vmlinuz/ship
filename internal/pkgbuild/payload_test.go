package pkgbuild

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readArMember(t *testing.T, path, member string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const magic = "!<arch>\n"
	rest := b[len(magic):]
	for len(rest) >= 60 {
		name := strings.TrimSpace(string(rest[:16]))
		var size int
		if _, err := fmt.Sscanf(strings.TrimSpace(string(rest[48:58])), "%d", &size); err != nil {
			t.Fatalf("bad ar size: %v", err)
		}
		data := rest[60 : 60+size]
		if name == member {
			return data
		}
		rest = rest[60+size:]
		if size%2 == 1 && len(rest) > 0 {
			rest = rest[1:]
		}
	}
	t.Fatalf("member %q not found in %s", member, path)
	return nil
}

func tarGzEntries(t *testing.T, data []byte) map[string]struct {
	Data []byte
	Mode int64
} {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]struct {
		Data []byte
		Mode int64
	}{}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err != nil {
			break
		}
		var b bytes.Buffer
		if _, err := b.ReadFrom(tr); err != nil {
			t.Fatal(err)
		}
		out[hdr.Name] = struct {
			Data []byte
			Mode int64
		}{Data: b.Bytes(), Mode: hdr.Mode}
	}
	return out
}

func tarEntries(t *testing.T, path string) map[string]struct {
	Data []byte
	Mode int64
} {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]struct {
		Data []byte
		Mode int64
	}{}
	tr := tar.NewReader(bytes.NewReader(b))
	for {
		hdr, err := tr.Next()
		if err != nil {
			break
		}
		var buf bytes.Buffer
		if _, err := buf.ReadFrom(tr); err != nil {
			t.Fatal(err)
		}
		out[hdr.Name] = struct {
			Data []byte
			Mode int64
		}{Data: buf.Bytes(), Mode: hdr.Mode}
	}
	return out
}

func TestResolvePackageConfiguredFilesScriptsAndAccounts(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "assets/app.conf"), "key=value\n")
	writeTestFile(t, filepath.Join(dir, "assets/tree/a.txt"), "a")
	writeTestFile(t, filepath.Join(dir, "assets/tree/sub/b.txt"), "b")
	writeTestFile(t, filepath.Join(dir, "assets/default.txt"), "default")
	writeTestFile(t, filepath.Join(dir, "scripts/preinst.sh"), "#!/bin/sh\necho custom-pre\n")
	writeTestFile(t, filepath.Join(dir, "scripts/postinst.sh"), "#!/bin/sh\necho custom-post\n")
	writeTestFile(t, filepath.Join(dir, "scripts/pre.sh"), "echo rpm-pre\n")
	writeTestFile(t, filepath.Join(dir, "scripts/post.sh"), "echo rpm-post\n")
	writeTestFile(t, filepath.Join(dir, "scripts/install.sh"), "case \"$ACTION\" in post) echo xbps-install ;; esac\n")
	writeTestFile(t, filepath.Join(dir, "scripts/remove.sh"), "case \"$ACTION\" in pre) echo xbps-remove ;; esac\n")
	writeTestFile(t, filepath.Join(dir, "man/demo.1"), ".TH demo 1\n")

	spec := PackageSpec{
		Group: "demo",
		User:  "demo",
		Files: []FileSpec{
			{Source: "assets/app.conf", Path: "etc/demo/app.conf", Mode: "0640", Config: true},
			{Source: "assets/tree", Path: "usr/share/demo"},
			{Source: "assets/default.txt"},
		},
		Scripts: ScriptSpec{
			Preinst: "scripts/preinst.sh", Postinst: "scripts/postinst.sh",
			Pre: "scripts/pre.sh", Post: "scripts/post.sh",
			Install: "scripts/install.sh", Remove: "scripts/remove.sh",
		},
	}
	resolved, err := ResolvePackage(dir, "demo", spec)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Group != "demo" || resolved.User != "demo" {
		t.Fatalf("accounts = %q/%q", resolved.Group, resolved.User)
	}
	byPath := map[string]InstallFile{}
	for _, ex := range resolved.Extras {
		byPath[ex.Path] = ex
	}
	conf, ok := byPath["etc/demo/app.conf"]
	if !ok || !conf.Config || conf.Mode != 0o640 || string(conf.Data) != "key=value\n" {
		t.Fatalf("config extra = %+v (ok=%v)", conf, ok)
	}
	for _, p := range []string{"usr/share/demo/a.txt", "usr/share/demo/sub/b.txt", "assets/default.txt", "usr/share/man/man1/demo.1"} {
		ex, ok := byPath[p]
		if !ok {
			t.Fatalf("missing resolved payload %q in %+v", p, resolved.Extras)
		}
		if p != "etc/demo/app.conf" && ex.Mode != 0o644 {
			t.Fatalf("%s mode = %04o", p, ex.Mode)
		}
	}
	if string(resolved.Scripts.Preinst) != "#!/bin/sh\necho custom-pre\n" ||
		string(resolved.Scripts.Postinst) != "#!/bin/sh\necho custom-post\n" ||
		string(resolved.Scripts.Pre) != "echo rpm-pre\n" ||
		string(resolved.Scripts.Post) != "echo rpm-post\n" ||
		!strings.Contains(string(resolved.Scripts.Install), "xbps-install") ||
		!strings.Contains(string(resolved.Scripts.Remove), "xbps-remove") {
		t.Fatalf("scripts = %+v", resolved.Scripts)
	}
}

func TestResolvePackageRejectsInvalidPayloadAndScripts(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "a.txt"), "a")
	writeTestFile(t, filepath.Join(dir, "b.txt"), "b")
	os.MkdirAll(filepath.Join(dir, "man"), 0o755)
	writeTestFile(t, filepath.Join(dir, "man", "demo.1"), "man")

	cases := []struct {
		name string
		spec PackageSpec
		want string
	}{
		{
			name: "duplicate between configured files",
			spec: PackageSpec{Files: []FileSpec{
				{Source: "a.txt", Path: "etc/x"},
				{Source: "b.txt", Path: "/etc/x"},
			}},
			want: "duplicate package payload path",
		},
		{
			name: "duplicate with discovered man page",
			spec: PackageSpec{Files: []FileSpec{{Source: "a.txt", Path: "usr/share/man/man1/demo.1"}}},
			want: "duplicate package payload path",
		},
		{
			name: "binary conflict",
			spec: PackageSpec{Files: []FileSpec{{Source: "a.txt", Path: "usr/bin/demo"}}},
			want: "conflicts with binary",
		},
		{
			name: "path traversal",
			spec: PackageSpec{Files: []FileSpec{{Source: "a.txt", Path: "../etc/passwd"}}},
			want: "escapes",
		},
		{
			name: "missing source",
			spec: PackageSpec{Files: []FileSpec{{Source: "missing.txt", Path: "etc/x"}}},
			want: "package file",
		},
		{
			name: "invalid mode",
			spec: PackageSpec{Files: []FileSpec{{Source: "a.txt", Path: "etc/x", Mode: "9999"}}},
			want: "invalid file mode",
		},
		{
			name: "missing script",
			spec: PackageSpec{Scripts: ScriptSpec{Preinst: "missing.sh"}},
			want: "package.scripts.preinst",
		},
		{
			name: "invalid group",
			spec: PackageSpec{Group: "bad;group"},
			want: "package.group",
		},
		{
			name: "invalid user",
			spec: PackageSpec{User: "bad user"},
			want: "package.user",
		},
		{
			name: "empty source",
			spec: PackageSpec{Files: []FileSpec{{Path: "etc/x"}}},
			want: "needs a source",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ResolvePackage(dir, "demo", tc.spec)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestBuildRejectsDuplicateAndReservedExtras(t *testing.T) {
	in := testInput(t)
	in.Extras = []InstallFile{
		{Path: "etc/x", Data: []byte("1")},
		{Path: "/etc/x", Data: []byte("2")},
	}
	if _, err := Build("deb", in); err == nil || !strings.Contains(err.Error(), "duplicate package payload path") {
		t.Fatalf("duplicate error = %v", err)
	}
	in = testInput(t)
	in.Extras = []InstallFile{{Path: "usr/bin/demo", Data: []byte("x")}}
	if _, err := Build("deb", in); err == nil || !strings.Contains(err.Error(), "conflicts with binary") {
		t.Fatalf("binary conflict error = %v", err)
	}
	in = testInput(t)
	in.Extras = []InstallFile{{Path: "../etc/x", Data: []byte("x")}}
	if _, err := Build("deb", in); err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("traversal error = %v", err)
	}
}

func TestBuildDebWithPayloadScriptsAndAccounts(t *testing.T) {
	in := testInput(t)
	in.Extras = []InstallFile{
		{Path: "etc/demo/demo.conf", Data: []byte("key=value\n"), Mode: 0o640, Config: true},
		{Path: "usr/share/demo/data.txt", Data: []byte("data\n"), Mode: 0o644},
	}
	in.Group = "demo"
	in.User = "demo"
	in.Scripts = Scripts{
		Preinst:  []byte("#!/bin/sh\necho custom-pre\n"),
		Postinst: []byte("#!/bin/sh\necho custom-post\n"),
	}
	p, err := Build("deb", in)
	if err != nil {
		t.Fatal(err)
	}
	control := tarGzEntries(t, readArMember(t, p, "control.tar.gz"))
	pre, ok := control["./preinst"]
	if !ok || pre.Mode != 0o755 {
		t.Fatalf("preinst = %+v (ok=%v)", pre, ok)
	}
	preText := string(pre.Data)
	for _, want := range []string{
		"#!/bin/sh",
		"getent group demo",
		"groupadd --system demo",
		"getent passwd demo",
		"useradd --system --gid demo --no-create-home --shell /usr/sbin/nologin demo",
		"echo custom-pre",
	} {
		if !strings.Contains(preText, want) {
			t.Fatalf("preinst missing %q:\n%s", want, preText)
		}
	}
	if strings.Index(preText, "groupadd") > strings.Index(preText, "echo custom-pre") {
		t.Fatalf("account setup must run before custom script:\n%s", preText)
	}
	post := control["./postinst"]
	if string(post.Data) != "#!/bin/sh\necho custom-post\n" || post.Mode != 0o755 {
		t.Fatalf("postinst = %+v", post)
	}
	conffiles := control["./conffiles"]
	if string(conffiles.Data) != "/etc/demo/demo.conf\n" {
		t.Fatalf("conffiles = %q", conffiles.Data)
	}
	data := tarGzEntries(t, readArMember(t, p, "data.tar.gz"))
	if got := data["./usr/share/demo/data.txt"]; string(got.Data) != "data\n" || got.Mode != 0o644 {
		t.Fatalf("payload data = %+v", got)
	}
	if got := data["./etc/demo/demo.conf"]; string(got.Data) != "key=value\n" || got.Mode != 0o640 {
		t.Fatalf("payload config = %+v", got)
	}

	// No custom preinst: generated script still receives a shebang.
	in = testInput(t)
	in.Group = "onlygroup"
	p, err = Build("deb", in)
	if err != nil {
		t.Fatal(err)
	}
	control = tarGzEntries(t, readArMember(t, p, "control.tar.gz"))
	pre = control["./preinst"]
	for _, want := range []string{"#!/bin/sh", "getent group onlygroup", "groupadd --system onlygroup"} {
		if !strings.Contains(string(pre.Data), want) {
			t.Fatalf("generated preinst missing %q:\n%s", want, pre.Data)
		}
	}
	if _, hasPost := control["./postinst"]; hasPost {
		t.Fatal("empty postinst should not be emitted")
	}
}

func TestBuildXbpsWithPayloadScriptsAndAccounts(t *testing.T) {
	in := testInput(t)
	in.Extras = []InstallFile{
		{Path: "etc/demo/demo.conf", Data: []byte("key=value\n"), Mode: 0o640, Config: true},
	}
	in.Group = "demo"
	in.User = "demo"
	custom := "case \"$ACTION\" in post) echo custom-xbps ;; esac\n"
	in.Scripts = Scripts{
		Install: []byte(custom),
		Remove:  []byte("case \"$ACTION\" in pre) echo remove-xbps ;; esac\n"),
	}
	p, err := Build("xbps", in)
	if err != nil {
		t.Fatal(err)
	}
	files := tarEntries(t, p)
	for _, name := range []string{"./INSTALL", "./REMOVE", "props.plist", "files.plist", "etc/demo/demo.conf"} {
		if _, ok := files[name]; !ok {
			t.Fatalf("missing %q in xbps archive: %v", name, keys(files))
		}
	}
	inst := files["./INSTALL"]
	if inst.Mode != 0o755 {
		t.Fatalf("INSTALL mode = %04o", inst.Mode)
	}
	instText := string(inst.Data)
	for _, want := range []string{"#!/bin/sh", "groupadd --system demo", "useradd --system --gid demo", "echo custom-xbps"} {
		if !strings.Contains(instText, want) {
			t.Fatalf("INSTALL missing %q:\n%s", want, instText)
		}
	}
	if files["props.plist"].Data == nil || !strings.Contains(string(files["props.plist"].Data), "<string>/etc/demo/demo.conf</string>") {
		t.Fatalf("props.plist missing conf_files:\n%s", files["props.plist"].Data)
	}
	filesPlist := string(files["files.plist"].Data)
	if !strings.Contains(filesPlist, "<key>conf_files</key>") ||
		!strings.Contains(filesPlist, "<string>etc/demo/demo.conf</string>") {
		t.Fatalf("files.plist missing conf_files entry:\n%s", filesPlist)
	}
}

func keys[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestBuildRpmWithPayloadScriptsAndAccounts(t *testing.T) {
	if _, err := exec.LookPath("rpmbuild"); err != nil {
		t.Skip("rpmbuild not installed")
	}
	in := testInput(t)
	in.Extras = []InstallFile{
		{Path: "etc/demo/demo.conf", Data: []byte("key=value\n"), Mode: 0o640, Config: true},
	}
	in.Group = "demo"
	in.User = "demo"
	in.Scripts = Scripts{
		Pre:  []byte("echo custom-rpm-pre 50%\n"),
		Post: []byte("echo custom-rpm-post\n"),
	}
	p, err := Build("rpm", in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("rpm"); err != nil {
		return
	}
	out, err := exec.Command("rpm", "-qp", "--scripts", p).Output()
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	for _, want := range []string{"getent group demo", "groupadd --system demo", "useradd --system --gid demo", "echo custom-rpm-pre 50%", "echo custom-rpm-post"} {
		if !strings.Contains(text, want) {
			t.Fatalf("rpm scripts missing %q:\n%s", want, text)
		}
	}
	confs, err := exec.Command("rpm", "-qp", "--configfiles", p).Output()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(confs), "/etc/demo/demo.conf") {
		t.Fatalf("rpm configfiles missing /etc/demo/demo.conf:\n%s", confs)
	}
	out, err = exec.Command("rpm", "-qlp", p).Output()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "/etc/demo/demo.conf") {
		t.Fatalf("rpm file list missing config:\n%s", out)
	}
}
