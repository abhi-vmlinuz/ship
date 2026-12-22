package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompletionPrintsScript(t *testing.T) {
	var out, errb bytes.Buffer
	if code := Run([]string{"completion", "bash"}, &out, &errb); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if !strings.Contains(out.String(), "add") {
		t.Fatalf("out = %q", out.String())
	}
}

func TestCompletionRejectsUnknownShell(t *testing.T) {
	var out, errb bytes.Buffer
	if code := Run([]string{"completion", "nope"}, &out, &errb); code != 2 {
		t.Fatalf("exit = %d", code)
	}
}

func completionScript(t *testing.T, shellName string) string {
	t.Helper()
	var out, errb bytes.Buffer
	if code := Run([]string{"completion", shellName}, &out, &errb); code != 0 {
		t.Fatalf("completion %s exit = %d", shellName, code)
	}
	return out.String()
}

func between(t *testing.T, s, start, end string) string {
	t.Helper()
	i := strings.Index(s, start)
	j := strings.Index(s, end)
	if i < 0 || j < 0 || j <= i {
		t.Fatalf("markers %q/%q missing in %q", start, end, s)
	}
	return s[i+len(start) : j]
}

func TestFishCompletionIsContextAware(t *testing.T) {
	fishBin, err := exec.LookPath("fish")
	if err != nil {
		t.Skip("fish not installed")
	}
	f := filepath.Join(t.TempDir(), "ship.fish")
	if err := os.WriteFile(f, []byte(completionScript(t, "fish")), 0o644); err != nil {
		t.Fatal(err)
	}
	script := `source $argv[1]
echo VERIFY
complete -C 'ship verify --'
echo RELEASE
complete -C 'ship release --'
echo BUMP
complete -C 'ship release --bump '
`
	cmd := exec.Command(fishBin, "-c", script, f)
	// Isolate from installed completions so only the embedded script is loaded.
	cmd.Env = append(os.Environ(), "XDG_CONFIG_HOME="+t.TempDir(), "XDG_DATA_HOME="+t.TempDir())
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	verifyPart := between(t, s, "VERIFY", "RELEASE")
	releasePart := between(t, s, "RELEASE", "BUMP")
	bumpPart := s[strings.Index(s, "BUMP")+len("BUMP"):]
	if !strings.Contains(verifyPart, "--tag") || strings.Contains(verifyPart, "--bump") {
		t.Fatalf("verify completions = %q", verifyPart)
	}
	if !strings.Contains(releasePart, "--bump") || !strings.Contains(releasePart, "--publish-only") {
		t.Fatalf("release completions = %q", releasePart)
	}
	if !strings.Contains(bumpPart, "patch") || !strings.Contains(bumpPart, "minor") || !strings.Contains(bumpPart, "major") {
		t.Fatalf("bump values = %q", bumpPart)
	}
}

func TestBashCompletionIsContextAware(t *testing.T) {
	bashBin, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not installed")
	}
	f := filepath.Join(t.TempDir(), "ship.bash")
	if err := os.WriteFile(f, []byte(completionScript(t, "bash")), 0o644); err != nil {
		t.Fatal(err)
	}
	script := `source "$1"
check() {
  local label="$1"; shift
  COMP_WORDS=("$@")
  COMP_CWORD=$(( ${#COMP_WORDS[@]} - 1 ))
  _ship_completions
  printf '%s => %s
' "$label" "${COMPREPLY[*]}"
}
check verify ship verify --
check release ship release --
check bump ship release --bump ""
check add ship add --
`
	out, err := exec.Command(bashBin, "-c", script, "bash", f).Output()
	if err != nil {
		t.Fatal(err)
	}
	lines := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		k, v, _ := strings.Cut(line, " => ")
		lines[k] = v
	}
	if v := lines["verify"]; !strings.Contains(v, "--tag") || strings.Contains(v, "--bump") {
		t.Fatalf("verify = %q", v)
	}
	if v := lines["release"]; !strings.Contains(v, "--bump") || !strings.Contains(v, "--resume") {
		t.Fatalf("release = %q", v)
	}
	if v := lines["bump"]; !strings.Contains(v, "patch") || strings.Contains(v, "release") {
		t.Fatalf("bump values = %q", v)
	}
	if v := lines["add"]; !strings.Contains(v, "--forge") || strings.Contains(v, "--json") {
		t.Fatalf("add = %q", v)
	}
}

func TestZshCompletionIsContextAware(t *testing.T) {
	s := completionScript(t, "zsh")
	verifyBlock := s[strings.Index(s, "verify)"):]
	verifyBlock = verifyBlock[:strings.Index(verifyBlock, ";;")]
	if strings.Contains(verifyBlock, "--bump") || !strings.Contains(verifyBlock, "--tag") {
		t.Fatalf("verify block = %q", verifyBlock)
	}
	releaseBlock := s[strings.Index(s, "release)"):]
	releaseBlock = releaseBlock[:strings.Index(releaseBlock, ";;")]
	if !strings.Contains(releaseBlock, "--bump") {
		t.Fatalf("release block = %q", releaseBlock)
	}
}

func TestCompletionsIncludeUpdate(t *testing.T) {
	for _, shellName := range []string{"bash", "zsh", "fish"} {
		s := completionScript(t, shellName)
		for _, want := range []string{"update", "onboard"} {
			if !strings.Contains(s, want) {
				t.Fatalf("%s completion is missing %s", shellName, want)
			}
		}
	}
}
