package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

// serveInput runs Serve over an in-memory stream and returns the decoded responses.
func serveInput(t *testing.T, lines ...string) []rpcResponse {
	t.Helper()
	var out bytes.Buffer
	if err := Serve(strings.NewReader(strings.Join(lines, "\n")+"\n"), &out); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	var resps []rpcResponse
	sc := bufio.NewScanner(&out)
	for sc.Scan() {
		var r rpcResponse
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatalf("response %q is not JSON: %v", sc.Text(), err)
		}
		resps = append(resps, r)
	}
	return resps
}

func requestLine(id int, method string, params any) string {
	m := map[string]any{"jsonrpc": "2.0", "id": id, "method": method}
	if params != nil {
		m["params"] = params
	}
	b, err := json.Marshal(m)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func notification(method string) string {
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": method})
	return string(b)
}

func callParams(name string, args any) map[string]any {
	p := map[string]any{"name": name}
	if args != nil {
		p["arguments"] = args
	}
	return p
}

// toolText decodes a tools/call result and returns its text and isError flag.
func toolText(t *testing.T, r rpcResponse) (string, bool) {
	t.Helper()
	if r.Error != nil {
		t.Fatalf("unexpected protocol error: %+v", r.Error)
	}
	var res toolResult
	if err := json.Unmarshal(r.Result, &res); err != nil {
		t.Fatalf("tool result %s: %v", r.Result, err)
	}
	var b strings.Builder
	for _, c := range res.Content {
		b.WriteString(c.Text)
	}
	return b.String(), res.IsError
}

func TestServeLifecycle(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir()) // doctor sees every tool missing, fast and offline

	resps := serveInput(t,
		requestLine(1, "initialize", map[string]any{
			"protocolVersion": "2025-06-18",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "test", "version": "0"},
		}),
		notification("notifications/initialized"),
		requestLine(2, "ping", nil),
		requestLine(3, "tools/list", nil),
		requestLine(4, "tools/call", callParams("ship_doctor", map[string]any{})),
		requestLine(5, "tools/call", callParams("ship_list_projects", nil)),
	)
	if len(resps) != 5 {
		t.Fatalf("got %d responses, want 5 (notifications must not reply)", len(resps))
	}

	// initialize
	var init struct {
		ProtocolVersion string         `json:"protocolVersion"`
		Capabilities    map[string]any `json:"capabilities"`
		ServerInfo      struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	if err := json.Unmarshal(resps[0].Result, &init); err != nil {
		t.Fatalf("initialize result: %v", err)
	}
	if init.ServerInfo.Name != "ship" {
		t.Errorf("serverInfo.name = %q, want ship", init.ServerInfo.Name)
	}
	if init.ProtocolVersion != "2025-06-18" {
		t.Errorf("protocolVersion = %q", init.ProtocolVersion)
	}
	if _, ok := init.Capabilities["tools"]; !ok {
		t.Errorf("capabilities missing tools: %v", init.Capabilities)
	}

	// ping
	if string(resps[1].Result) != "{}" {
		t.Errorf("ping result = %s, want {}", resps[1].Result)
	}

	// tools/list
	var list struct {
		Tools []struct {
			Name        string         `json:"name"`
			Description string         `json:"description"`
			InputSchema map[string]any `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(resps[2].Result, &list); err != nil {
		t.Fatalf("tools/list result: %v", err)
	}
	got := map[string]bool{}
	for _, tl := range list.Tools {
		got[tl.Name] = true
		if tl.Description == "" {
			t.Errorf("%s: empty description", tl.Name)
		}
		if tl.InputSchema["type"] != "object" {
			t.Errorf("%s: inputSchema type = %v, want object", tl.Name, tl.InputSchema["type"])
		}
	}
	for _, want := range []string{"ship_list_projects", "ship_project_status", "ship_doctor", "ship_version", "ship_release", "ship_verify"} {
		if !got[want] {
			t.Errorf("tools/list missing %s", want)
		}
	}

	// ship_doctor
	text, isErr := toolText(t, resps[3])
	if isErr {
		t.Fatalf("ship_doctor failed: %s", text)
	}
	if !strings.Contains(text, "git") || !strings.Contains(text, "missing") {
		t.Errorf("ship_doctor output = %q", text)
	}

	// ship_list_projects with an empty registry
	text, isErr = toolText(t, resps[4])
	if isErr {
		t.Fatalf("ship_list_projects failed: %s", text)
	}
	if !strings.Contains(text, "no projects registered") {
		t.Errorf("ship_list_projects output = %q", text)
	}
}

func TestServeProtocolErrors(t *testing.T) {
	resps := serveInput(t,
		requestLine(1, "tools/nope", nil),
		`{not json`,
	)
	if len(resps) != 2 {
		t.Fatalf("got %d responses, want 2", len(resps))
	}
	if resps[0].Error == nil || resps[0].Error.Code != -32601 {
		t.Errorf("unknown method error = %+v, want -32601", resps[0].Error)
	}
	if string(resps[0].ID) != "1" {
		t.Errorf("unknown method id = %s, want 1", resps[0].ID)
	}
	if resps[1].Error == nil || resps[1].Error.Code != -32700 {
		t.Errorf("malformed input error = %+v, want -32700", resps[1].Error)
	}
}

func TestToolErrorsAreResults(t *testing.T) {
	resps := serveInput(t,
		requestLine(1, "tools/call", callParams("no_such_tool", nil)),
		requestLine(2, "tools/call", callParams("ship_project_status", map[string]any{"project": filepath.Join(t.TempDir(), "gone")})),
	)
	for i, r := range resps {
		if r.Error != nil {
			t.Fatalf("response %d: tool failures must not be protocol errors: %+v", i, r.Error)
		}
	}
	text, isErr := toolText(t, resps[0])
	if !isErr || !strings.Contains(text, "unknown tool") {
		t.Errorf("unknown tool result = %q isError=%v", text, isErr)
	}
	text, isErr = toolText(t, resps[1])
	if !isErr {
		t.Errorf("missing project should be a tool error, got %q", text)
	}
}

func TestVersionToolShowAndSet(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir := t.TempDir()
	vfile := filepath.Join(dir, "version.go")
	if err := os.WriteFile(vfile, []byte("package main\n\nconst Version = \"0.1.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := config.SaveProject(dir, config.Project{
		Name:    "demo",
		Version: config.ProjectVersion{Files: []config.VersionFile{{Path: "version.go", Pattern: `const Version = "{{version}}"`}}},
	}); err != nil {
		t.Fatal(err)
	}

	resps := serveInput(t,
		requestLine(1, "tools/call", callParams("ship_version", map[string]any{"project": dir, "set": "1.2.3"})),
		requestLine(2, "tools/call", callParams("ship_version", map[string]any{"project": dir, "json": true})),
	)
	if text, isErr := toolText(t, resps[0]); isErr {
		t.Fatalf("ship_version set failed: %s", text)
	}
	b, err := os.ReadFile(vfile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"1.2.3"`) {
		t.Fatalf("version file not rewritten: %s", b)
	}
	text, isErr := toolText(t, resps[1])
	if isErr {
		t.Fatalf("ship_version show failed: %s", text)
	}
	if !strings.Contains(text, `"value": "1.2.3"`) {
		t.Errorf("ship_version json = %s", text)
	}
}

func TestReleaseRequiresConfirmForRealRun(t *testing.T) {
	no, yes := false, true
	cases := []struct {
		name    string
		args    releaseArgs
		wantDry bool
	}{
		{"default", releaseArgs{}, true},
		{"dry_run false without confirm", releaseArgs{DryRun: &no}, true},
		{"dry_run true with confirm", releaseArgs{DryRun: &yes, Confirm: true}, true},
		{"confirmed real run", releaseArgs{DryRun: &no, Confirm: true}, false},
	}
	for _, tc := range cases {
		got, _ := tc.args.effectiveDryRun()
		if got != tc.wantDry {
			t.Errorf("%s: dry run = %v, want %v", tc.name, got, tc.wantDry)
		}
	}
}

func initRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "config", "user.email", "t@example.com")
	gitIn(t, dir, "config", "user.name", "t")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, dir, "init")
	return dir
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func gitCommitAll(t *testing.T, dir, msg string) {
	t.Helper()
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", msg)
}

func TestReleaseToolDefaultsToDryRun(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("SHIP_LOCAL_DIR", t.TempDir())

	repo := initRepo(t)
	key := filepath.Join(t.TempDir(), "minisign.key")
	if err := os.WriteFile(key, []byte("k"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := config.SaveGlobal(config.Global{Sign: config.SignConfig{Key: key}}); err != nil {
		t.Fatal(err)
	}
	if err := config.SaveProject(repo, config.Project{
		Name: "demo", Forge: "local", Owner: "o", Repo: "r",
		Build: config.ProjectBuild{Adapter: "generic", Command: "true", Targets: []string{"linux/amd64"}},
	}); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, repo, "ship config")

	resps := serveInput(t,
		requestLine(1, "tools/call", callParams("ship_release", map[string]any{"project": repo, "tag": "v0.1.0"})),
		requestLine(2, "tools/call", callParams("ship_release", map[string]any{"project": repo, "tag": "v0.1.0", "dry_run": false})),
	)
	if len(resps) != 2 {
		t.Fatalf("responses = %d, want 2", len(resps))
	}
	text, isErr := toolText(t, resps[0])
	if isErr {
		t.Fatalf("release dry run failed: %s", text)
	}
	if !strings.Contains(text, "dry run: demo v0.1.0") || !strings.Contains(text, "would tag v0.1.0") {
		t.Errorf("expected a full dry run, got: %s", text)
	}

	text, isErr = toolText(t, resps[1])
	if isErr {
		t.Fatalf("second release failed: %s", text)
	}
	if !strings.Contains(text, "confirm is required") || !strings.Contains(text, "dry run:") {
		t.Errorf("dry_run=false without confirm must stay a dry run, got: %s", text)
	}

	out, err := exec.Command("git", "-C", repo, "tag", "--list").Output()
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(out)) != "" {
		t.Fatalf("dry run created tags: %s", out)
	}
}
