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
	"github.com/abhi-vmlinuz/ship/internal/history"
	"github.com/abhi-vmlinuz/ship/internal/pipeline"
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
	for _, want := range []string{"ship_list_projects", "ship_project_status", "ship_doctor", "ship_version", "ship_release", "ship_verify", "ship_attach"} {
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

func toolAnnotations(t *testing.T) map[string]map[string]any {
	t.Helper()
	resps := serveInput(t, requestLine(1, "initialize", map[string]any{}), requestLine(2, "tools/list", nil))
	var list struct {
		Tools []struct {
			Name        string         `json:"name"`
			Annotations map[string]any `json:"annotations"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(resps[1].Result, &list); err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for _, tl := range list.Tools {
		out[tl.Name] = tl.Annotations
	}
	return out
}

func TestToolAnnotations(t *testing.T) {
	ann := toolAnnotations(t)
	if v, _ := ann["ship_list_projects"]["readOnlyHint"].(bool); !v {
		t.Fatalf("list_projects not read-only: %v", ann["ship_list_projects"])
	}
	if v, _ := ann["ship_release"]["destructiveHint"].(bool); !v {
		t.Fatalf("release not destructive: %v", ann["ship_release"])
	}
	if v, _ := ann["ship_release"]["readOnlyHint"].(bool); v {
		t.Fatal("release marked read-only")
	}
	if _, ok := ann["ship_config"]; !ok {
		t.Fatal("new tools missing from tools/list")
	}
}

func runGitMCP(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func TestAddProjectTool(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	repo := t.TempDir()
	runGitMCP(t, repo, "init", "-q")
	runGitMCP(t, repo, "remote", "add", "origin", "git@github.com:me/r.git")
	os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module example.com/r\n"), 0o644)
	resps := serveInput(t, requestLine(1, "initialize", map[string]any{}),
		requestLine(2, "tools/call", callParams("ship_add_project", map[string]any{"path": repo})))
	text, isErr := toolText(t, resps[1])
	if isErr || !strings.Contains(text, "added") {
		t.Fatalf("text = %q isErr = %v", text, isErr)
	}
	reg, _ := config.LoadRegistry()
	if len(reg) != 1 || reg[0] != repo {
		t.Fatalf("registry = %v", reg)
	}
}

func TestInitProjectTool(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module example.com/r\n"), 0o644)
	resps := serveInput(t, requestLine(1, "initialize", map[string]any{}),
		requestLine(2, "tools/call", callParams("ship_init_project", map[string]any{"path": repo})))
	text, isErr := toolText(t, resps[1])
	if isErr || !strings.Contains(text, "wrote") {
		t.Fatalf("text = %q isErr = %v", text, isErr)
	}
	if _, err := os.Stat(filepath.Join(repo, "ship.toml")); err != nil {
		t.Fatal(err)
	}
}

func TestJournalAndNotesTools(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	repo := t.TempDir()
	runGitMCP(t, repo, "init", "-q")
	runGitMCP(t, repo, "config", "user.email", "t@example.com")
	runGitMCP(t, repo, "config", "user.name", "t")
	os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a"), 0o644)
	runGitMCP(t, repo, "add", "-A")
	runGitMCP(t, repo, "commit", "-q", "-m", "init")
	runGitMCP(t, repo, "tag", "v0.1.0")
	os.WriteFile(filepath.Join(repo, "b.txt"), []byte("b"), 0o644)
	runGitMCP(t, repo, "add", "-A")
	runGitMCP(t, repo, "commit", "-q", "-m", "feat: second thing")
	if err := config.SaveProject(repo, config.Project{Name: "demo"}); err != nil {
		t.Fatal(err)
	}
	if err := config.SaveRegistry([]string{repo}); err != nil {
		t.Fatal(err)
	}
	j := &pipeline.Journal{Tag: "v0.1.0", Steps: map[string]pipeline.StepState{
		"build": {Status: pipeline.StatusFailed, Error: "boom"},
	}, Assets: []string{"/tmp/demo_0.1.0_linux_amd64.tar.gz"}}
	if err := j.Save(pipeline.JournalPath("demo", "v0.1.0")); err != nil {
		t.Fatal(err)
	}

	resps := serveInput(t, requestLine(1, "initialize", map[string]any{}),
		requestLine(2, "tools/call", callParams("ship_journal", map[string]any{"project": "demo"})),
		requestLine(3, "tools/call", callParams("ship_notes", map[string]any{"project": "demo"})))
	text, isErr := toolText(t, resps[1])
	if isErr || !strings.Contains(text, "build") || !strings.Contains(text, "boom") || !strings.Contains(text, "demo_0.1.0_linux_amd64.tar.gz") {
		t.Fatalf("journal text = %q", text)
	}
	notesText, isErr := toolText(t, resps[2])
	if isErr || !strings.Contains(notesText, "What changed") || !strings.Contains(notesText, "second thing") {
		t.Fatalf("notes = %q isErr = %v", notesText, isErr)
	}
}

func TestReleaseLogTool(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	path := filepath.Join(config.StateDir(), "history.jsonl")
	if err := history.Append(path, history.Entry{Project: "demo", Tag: "v0.1.0", At: "now"}); err != nil {
		t.Fatal(err)
	}
	resps := serveInput(t, requestLine(1, "initialize", map[string]any{}),
		requestLine(2, "tools/call", callParams("ship_release_log", map[string]any{"limit": 1})))
	text, isErr := toolText(t, resps[1])
	if isErr || !strings.Contains(text, "v0.1.0") || !strings.Contains(text, "demo") {
		t.Fatalf("text = %q", text)
	}
}

func TestConfigTool(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	resps := serveInput(t, requestLine(1, "initialize", map[string]any{}),
		requestLine(2, "tools/call", callParams("ship_config", map[string]any{"action": "get"})),
		requestLine(3, "tools/call", callParams("ship_config", map[string]any{"action": "set", "key": "concurrency", "value": "8"})))
	if text, _ := toolText(t, resps[1]); !strings.Contains(text, "linux/amd64") {
		t.Fatalf("get = %q", text)
	}
	if text, isErr := toolText(t, resps[2]); isErr || !strings.Contains(text, "concurrency = 8") {
		t.Fatalf("set = %q", text)
	}
	g, err := config.LoadGlobal()
	if err != nil || g.Build.Concurrency != 8 {
		t.Fatalf("global = %+v %v", g, err)
	}
}

func TestProjectStatusWorkspaceAndChannel(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := initRepo(t)
	if err := config.SaveProject(dir, config.Project{
		Name:       "nexus",
		Forge:      "github",
		Owner:      "me",
		Repo:       "nexus",
		Prerelease: "beta",
		Build:      config.ProjectBuild{Adapter: "multi", Asset: "flat", Targets: []string{"linux/amd64"}},
		Components: []config.Component{
			{Name: "nexus-cli", Path: "nexus-cli", Adapter: "go", Bins: []string{"nexus-cli=example.com/nexus/nexus-cli"}},
			{Name: "nexus-node-agent", Path: "nexus-node-agent", Adapter: "rust"},
		},
		Version: config.ProjectVersion{Files: []config.VersionFile{
			{Path: "Cargo.toml", Section: "package", Pattern: `version = "{{version}}"`},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	resps := serveInput(t,
		requestLine(1, "initialize", map[string]any{}),
		requestLine(2, "tools/call", callParams("ship_project_status", map[string]any{"project": dir})),
	)
	text, isErr := toolText(t, resps[1])
	if isErr {
		t.Fatalf("status failed: %s", text)
	}
	for _, want := range []string{
		"adapter:  multi", "asset:    flat", "channel:  prerelease beta",
		"component: nexus-cli (nexus-cli, go)", "component: nexus-node-agent (nexus-node-agent, rust)",
		"([package] version",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in:\n%s", want, text)
		}
	}
}

func TestReleaseToolPrereleaseAndStable(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("SHIP_LOCAL_DIR", t.TempDir())

	repo := initRepo(t)
	runGitMCP(t, repo, "remote", "add", "origin", "git@github.com:me/nexus.git")
	key := filepath.Join(t.TempDir(), "minisign.key")
	if err := os.WriteFile(key, []byte("k"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := config.SaveGlobal(config.Global{Sign: config.SignConfig{Key: key}}); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(repo, "cli"), 0o755)
	if err := os.WriteFile(filepath.Join(repo, "cli", "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := config.SaveProject(repo, config.Project{
		Name: "nexus", Forge: "local", Owner: "o", Repo: "r", Prerelease: "beta",
		Build: config.ProjectBuild{Adapter: "multi", Asset: "flat", Targets: []string{"linux/amd64"}},
		Components: []config.Component{
			{Name: "nexus-cli", Path: "cli", Adapter: "generic", Command: "true"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, repo, "ship config")
	gitIn(t, repo, "tag", "v0.1.2-beta")

	resps := serveInput(t,
		requestLine(1, "initialize", map[string]any{}),
		requestLine(2, "tools/call", callParams("ship_release", map[string]any{"project": repo, "targets": "linux/amd64"})),
		requestLine(3, "tools/call", callParams("ship_release", map[string]any{"project": repo, "targets": "linux/amd64", "stable": true})),
	)
	text, isErr := toolText(t, resps[1])
	if isErr {
		t.Fatalf("beta dry run failed: %s", text)
	}
	for _, want := range []string{"would build nexus-cli for linux/amd64", "would package flat binaries for linux/amd64", "would tag v0.1.2-beta.1"} {
		if !strings.Contains(text, want) {
			t.Fatalf("beta dry run missing %q:\n%s", want, text)
		}
	}
	text, isErr = toolText(t, resps[2])
	if isErr {
		t.Fatalf("stable dry run failed: %s", text)
	}
	if !strings.Contains(text, "would tag v0.1.2 ") {
		t.Fatalf("stable dry run did not graduate beta:\n%s", text)
	}
}

func TestReleaseToolRetagDryRun(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("SHIP_LOCAL_DIR", t.TempDir())
	repo := initRepo(t)
	runGitMCP(t, repo, "remote", "add", "origin", "git@github.com:me/demo.git")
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
	gitIn(t, repo, "tag", "v0.1.0")

	resps := serveInput(t, requestLine(1, "initialize", map[string]any{}),
		requestLine(2, "tools/call", callParams("ship_release", map[string]any{
			"project": repo, "tag": "v0.1.0", "retag": true, "targets": "linux/amd64",
		})))
	text, isErr := toolText(t, resps[1])
	if isErr {
		t.Fatalf("retag dry run failed: %s", text)
	}
	if !strings.Contains(text, "would move tag v0.1.0 to HEAD") {
		t.Fatalf("retag dry run missing move message:\n%s", text)
	}
}

func TestUpdateToolsAndConfig(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	old := Version
	Version = "0.1.3"
	defer func() { Version = old }()

	resps := serveInput(t,
		requestLine(1, "tools/list", nil),
		requestLine(2, "tools/call", callParams("ship_update_status", nil)),
		requestLine(3, "tools/call", callParams("ship_update", map[string]any{"action": "install"})),
		requestLine(4, "tools/call", callParams("ship_config", map[string]any{"action": "set", "key": "update.channel", "value": "beta"})),
		requestLine(5, "tools/call", callParams("ship_config", map[string]any{"action": "set", "key": "update.check_interval", "value": "nope"})),
	)
	var list struct {
		Tools []struct{ Name string } `json:"tools"`
	}
	if err := json.Unmarshal(resps[0].Result, &list); err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tl := range list.Tools {
		names[tl.Name] = true
	}
	for _, want := range []string{"ship_update_status", "ship_update"} {
		if !names[want] {
			t.Fatalf("tools/list missing %s", want)
		}
	}
	text, isErr := toolText(t, resps[1])
	if isErr || !strings.Contains(text, "channel:") || !strings.Contains(text, "0.1.3") {
		t.Fatalf("update status = %q isError=%v", text, isErr)
	}
	text, isErr = toolText(t, resps[2])
	if !isErr || !strings.Contains(text, "confirm=true") {
		t.Fatalf("install without confirm = %q isError=%v", text, isErr)
	}
	if text, isErr := toolText(t, resps[3]); isErr {
		t.Fatalf("config set failed: %s", text)
	}
	g, err := config.LoadGlobal()
	if err != nil || g.Update.Channel != "beta" {
		t.Fatalf("global update = %+v err=%v", g.Update, err)
	}
	if text, isErr := toolText(t, resps[4]); !isErr || !strings.Contains(text, "unknown update check interval") {
		t.Fatalf("invalid interval = %q isError=%v", text, isErr)
	}
}

func TestOnboardToolSharedAndIdempotent(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	bin := t.TempDir()
	script := `#!/bin/sh
pub=""
key=""
prev=""
for a in "$@"; do
  if [ "$prev" = "-p" ]; then pub="$a"; fi
  if [ "$prev" = "-s" ]; then key="$a"; fi
  prev="$a"
done
printf 'stub-secret\n' > "$key"
printf 'untrusted comment: minisign public key STUB\nRWSfUDYXItakmrwrk70dj0/vFBkzwKtaMFDa37nh4tzMJBeRkQAMxKM8\n' > "$pub"
`
	if err := os.WriteFile(filepath.Join(bin, "minisign"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	resps := serveInput(t,
		requestLine(1, "tools/call", callParams("ship_onboard", map[string]any{"action": "status"})),
		requestLine(2, "tools/call", callParams("ship_onboard", map[string]any{"action": "run"})),
		requestLine(3, "tools/call", callParams("ship_onboard", map[string]any{"action": "run"})),
	)
	text, isErr := toolText(t, resps[0])
	if isErr || !strings.Contains(text, "done: false") || !strings.Contains(text, "minisign.key") {
		t.Fatalf("status = %q isError=%v", text, isErr)
	}
	text, isErr = toolText(t, resps[1])
	if isErr || !strings.Contains(text, "onboarded ship") {
		t.Fatalf("first run = %q isError=%v", text, isErr)
	}
	text, isErr = toolText(t, resps[2])
	if isErr || !strings.Contains(text, "already onboarded") {
		t.Fatalf("second run = %q isError=%v", text, isErr)
	}
}

func TestAttachToolEditsNotes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dist := t.TempDir()
	t.Setenv("SHIP_LOCAL_DIR", dist)
	repo := t.TempDir()
	if err := config.SaveProject(repo, config.Project{Name: "demo", Forge: "local", Owner: "o", Repo: "r"}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dist, "v0.1.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	notesFile := filepath.Join(t.TempDir(), "notes.md")
	notes := "## New description\n"
	if err := os.WriteFile(notesFile, []byte(notes), 0o644); err != nil {
		t.Fatal(err)
	}
	resps := serveInput(t,
		requestLine(1, "tools/call", callParams("ship_attach", map[string]any{"project": repo, "tag": "v0.1.0", "notes_file": notesFile})),
	)
	text, isErr := toolText(t, resps[0])
	if isErr || !strings.Contains(text, "would edit release notes") {
		t.Fatalf("dry run = %q isError=%v", text, isErr)
	}
	if _, err := os.Stat(filepath.Join(dist, ".notes", "v0.1.0.md")); !os.IsNotExist(err) {
		t.Fatal("dry run wrote release notes")
	}
	resps = serveInput(t,
		requestLine(1, "tools/call", callParams("ship_attach", map[string]any{"project": repo, "tag": "v0.1.0", "notes_file": notesFile, "dry_run": false})),
		requestLine(2, "tools/call", callParams("ship_attach", map[string]any{"project": repo, "tag": "v0.1.0", "notes_file": notesFile, "dry_run": false, "confirm": true})),
	)
	text, isErr = toolText(t, resps[0])
	if isErr || !strings.Contains(text, "confirm is required") {
		t.Fatalf("unconfirmed = %q isError=%v", text, isErr)
	}
	text, isErr = toolText(t, resps[1])
	if isErr || !strings.Contains(text, "updated release notes") {
		t.Fatalf("attach notes = %q isError=%v", text, isErr)
	}
	if b, err := os.ReadFile(filepath.Join(dist, ".notes", "v0.1.0.md")); err != nil || string(b) != notes {
		t.Fatalf("notes file = %q err=%v", b, err)
	}
}

func TestInitProjectToolPassesFormats(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	resps := serveInput(t,
		requestLine(1, "tools/call", callParams("ship_init_project", map[string]any{"path": dir, "formats": "deb,rpm"})),
	)
	text, isErr := toolText(t, resps[0])
	if isErr {
		t.Fatalf("ship_init_project failed: %s", text)
	}
	p, err := config.LoadProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(p.Package.Formats, ","); got != "tar.gz,deb,rpm" {
		t.Fatalf("formats = %q", got)
	}
}
