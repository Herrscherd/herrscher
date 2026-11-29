package agent

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestStoreCreateWritesTags(t *testing.T) {
	s := NewStore(t.TempDir())
	a, err := s.Create(CreateSpec{Name: "reviewer", Tags: []string{"role:reviewer", "review"}})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	buf, err := os.ReadFile(filepath.Join(a.Home, "TAGS"))
	if err != nil {
		t.Fatalf("read TAGS: %v", err)
	}
	if !strings.Contains(string(buf), "role:reviewer") {
		t.Fatalf("TAGS missing role: %q", buf)
	}
	got, ok := s.Get("reviewer")
	if !ok {
		t.Fatal("get after create")
	}
	if len(got.Tags) != 2 || got.Tags[0] != "role:reviewer" {
		t.Fatalf("tags round-trip: %+v", got.Tags)
	}
}

func TestStoreSetSoul(t *testing.T) {
	s := NewStore(t.TempDir())
	a, err := s.Create(CreateSpec{Name: "reviewer", Soul: "old"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err = s.SetSoul("reviewer", "new soul body"); err != nil {
		t.Fatalf("set-soul: %v", err)
	}
	buf, err := os.ReadFile(filepath.Join(a.Home, "SOUL.md"))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(buf) != "new soul body" {
		t.Fatalf("soul not updated: %q", buf)
	}
	if err := s.SetSoul("ghost", "x"); err == nil {
		t.Fatal("expected error for absent agent")
	}
}

func TestStoreCreateSeedsFiles(t *testing.T) {
	s := NewStore(t.TempDir())
	a, err := s.Create(CreateSpec{Name: "roblox", Soul: "You are Roblox.", MCP: "neublox serve --project {{WORKTREE}}"})
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != "roblox" {
		t.Fatalf("name = %q", a.Name)
	}

	soul, err := os.ReadFile(filepath.Join(a.Home, "SOUL.md"))
	if err != nil || string(soul) != "You are Roblox." {
		t.Fatalf("SOUL.md = %q err=%v", soul, err)
	}

	mcp, err := os.ReadFile(filepath.Join(a.Home, "mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		MCPServers map[string]struct {
			Type    string   `json:"type"`
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	if err = json.Unmarshal(mcp, &cfg); err != nil {
		t.Fatalf("mcp.json invalid: %v\n%s", err, mcp)
	}
	srv, ok := cfg.MCPServers["neublox"]
	if !ok || srv.Type != "stdio" || srv.Command != "neublox" {
		t.Fatalf("neublox server wrong: %+v", cfg.MCPServers)
	}
	if strings.Join(srv.Args, " ") != "serve --project {{WORKTREE}}" {
		t.Fatalf("args = %v", srv.Args)
	}

	settings, err := os.ReadFile(filepath.Join(a.Home, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(settings), `"enableAllProjectMcpServers": true`) {
		t.Fatalf("settings missing enable flag:\n%s", settings)
	}
	if !strings.Contains(string(settings), "mcp__neublox__*") {
		t.Fatalf("settings missing mcp allow:\n%s", settings)
	}
}

func TestStoreCreateDefaultSoulAndNoMCP(t *testing.T) {
	s := NewStore(t.TempDir())
	a, err := s.Create(CreateSpec{Name: "plain"})
	if err != nil {
		t.Fatal(err)
	}
	soul, err := os.ReadFile(filepath.Join(a.Home, "SOUL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(soul), "companion") {
		t.Fatalf("default soul not seeded:\n%s", soul)
	}
	mcp, err := os.ReadFile(filepath.Join(a.Home, "mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mcp), `"mcpServers"`) || strings.Contains(string(mcp), "stdio") {
		t.Fatalf("expected empty mcpServers, got:\n%s", mcp)
	}
}

func TestCreateStoresAndReadsCmd(t *testing.T) {
	s := NewStore(t.TempDir())
	if _, err := s.Create(CreateSpec{Name: "b", Backend: "codex", Cmd: "codex --model gpt-5.6"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, ok := s.Get("b")
	if !ok {
		t.Fatal("agent not found")
	}
	if got.Cmd != "codex --model gpt-5.6" {
		t.Fatalf("Cmd = %q, want codex --model gpt-5.6", got.Cmd)
	}
	if _, err := s.Create(CreateSpec{Name: "n"}); err != nil {
		t.Fatalf("create n: %v", err)
	}
	n, _ := s.Get("n")
	if n.Cmd != "" {
		t.Fatalf("Cmd = %q, want empty", n.Cmd)
	}
}

func TestStoreCreateBackendRoundTrip(t *testing.T) {
	s := NewStore(t.TempDir())
	a, err := s.Create(CreateSpec{Name: "codex-agent", Backend: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	backend, err := os.ReadFile(filepath.Join(a.Home, "backend"))
	if err != nil || string(backend) != "codex" {
		t.Fatalf("backend file = %q, err=%v", backend, err)
	}
	got, ok := s.Get("codex-agent")
	if !ok || got.Backend != "codex" {
		t.Fatalf("Get Backend = %q, ok=%v; want codex", got.Backend, ok)
	}
}

func TestStoreCreateDuplicate(t *testing.T) {
	s := NewStore(t.TempDir())
	if _, err := s.Create(CreateSpec{Name: "x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(CreateSpec{Name: "x"}); err == nil {
		t.Fatal("expected duplicate error")
	}
}

func TestStoreGetAndList(t *testing.T) {
	s := NewStore(t.TempDir())
	if _, ok := s.Get("nope"); ok {
		t.Fatal("Get on missing should be false")
	}
	if _, err := s.Create(CreateSpec{Name: "b"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(CreateSpec{Name: "a"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "a" || got[1].Name != "b" {
		t.Fatalf("List = %+v (want sorted a,b)", got)
	}
	if a, ok := s.Get("a"); !ok || a.Name != "a" {
		t.Fatalf("Get a = %+v ok=%v", a, ok)
	}
	if _, ok := s.Get("../x"); ok {
		t.Fatal("Get must reject traversal names")
	}
}

func TestStoreCreateRejectsBadName(t *testing.T) {
	s := NewStore(t.TempDir())
	for _, n := range []string{"", ".", "a/b", "..", "../x"} {
		if _, err := s.Create(CreateSpec{Name: n}); err == nil {
			t.Fatalf("name %q should be rejected", n)
		}
	}
}

func TestSetUserRejectsOverBudget(t *testing.T) {
	s := NewStore(t.TempDir())
	if _, err := s.Create(CreateSpec{Name: "alice", Soul: "s"}); err != nil {
		t.Fatal(err)
	}
	s.SetUserBudget(50)
	err := s.SetUser("alice", strings.Repeat("é", 100))
	var be *contracts.BudgetError
	if !errors.As(err, &be) {
		t.Fatalf("want *contracts.BudgetError, got %T (%v)", err, err)
	}
	if be.Runes != 100 || be.Limit != 50 {
		t.Fatalf("got Runes=%d Limit=%d", be.Runes, be.Limit)
	}
	if _, err := os.Stat(filepath.Join(s.Root(), "alice", "USER.md")); !os.IsNotExist(err) {
		t.Fatal("USER.md must not be written when over budget")
	}
}

func TestSetUserWritesUnderBudget(t *testing.T) {
	s := NewStore(t.TempDir())
	if _, err := s.Create(CreateSpec{Name: "alice", Soul: "s"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetUser("alice", "prefers Go"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(s.Root(), "alice", "USER.md"))
	if err != nil || string(got) != "prefers Go" {
		t.Fatalf("got %q err %v", got, err)
	}
}

func TestSetUserZeroBudgetDisablesCheck(t *testing.T) {
	s := NewStore(t.TempDir())
	if _, err := s.Create(CreateSpec{Name: "alice", Soul: "s"}); err != nil {
		t.Fatal(err)
	}
	s.SetUserBudget(0)
	if err := s.SetUser("alice", strings.Repeat("x", 5000)); err != nil {
		t.Fatalf("zero budget should disable, got %v", err)
	}
}

func TestSetUserMissingAgentErrors(t *testing.T) {
	s := NewStore(t.TempDir())
	if err := s.SetUser("ghost", "x"); err == nil {
		t.Fatal("want error for missing agent")
	}
	if _, err := os.Stat(filepath.Join(s.Root(), "ghost")); !os.IsNotExist(err) {
		t.Fatal("SetUser must not create a home")
	}
}

func TestGetReadsTags(t *testing.T) {
	root := t.TempDir()
	s := NewStore(root)
	if _, err := s.Create(CreateSpec{Name: "netter", Soul: "x"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "netter", "TAGS"), []byte("network, Sockets\nhttp"), 0o644); err != nil {
		t.Fatalf("write TAGS: %v", err)
	}
	a, ok := s.Get("netter")
	if !ok {
		t.Fatal("Get netter = !ok")
	}
	got := strings.Join(a.Tags, ",")
	if got != "network,sockets,http" {
		t.Fatalf("Tags = %q, want network,sockets,http", got)
	}
}

func TestGetNoTagsFileYieldsNil(t *testing.T) {
	root := t.TempDir()
	s := NewStore(root)
	if _, err := s.Create(CreateSpec{Name: "bare", Soul: "x"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	a, ok := s.Get("bare")
	if !ok || a.Tags != nil {
		t.Fatalf("bare Tags = %v, want nil", a.Tags)
	}
}

func TestListReadsTags(t *testing.T) {
	root := t.TempDir()
	s := NewStore(root)
	for _, n := range []string{"a", "b"} {
		if _, err := s.Create(CreateSpec{Name: n, Soul: "x"}); err != nil {
			t.Fatalf("create %s: %v", n, err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "a", "TAGS"), []byte("lua  roblox"), 0o644); err != nil {
		t.Fatalf("write TAGS: %v", err)
	}
	list, err := s.List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 2 || list[0].Name != "a" {
		t.Fatalf("list = %+v", list)
	}
	if strings.Join(list[0].Tags, ",") != "lua,roblox" {
		t.Fatalf("a.Tags = %v", list[0].Tags)
	}
	if list[1].Tags != nil {
		t.Fatalf("b.Tags = %v, want nil", list[1].Tags)
	}
}

func TestGetReadsWorkerModels(t *testing.T) {
	root := t.TempDir()
	s := NewStore(root)
	if _, err := s.Create(CreateSpec{Name: "lead", Soul: "x"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	content := "research = claude-haiku-5-5\n\nsummary=gpt-mini\n"
	if err := os.WriteFile(filepath.Join(root, "lead", "worker-models"), []byte(content), 0o644); err != nil {
		t.Fatalf("write worker-models: %v", err)
	}
	a, ok := s.Get("lead")
	if !ok {
		t.Fatal("Get lead = !ok")
	}
	if a.WorkerModelsErr != nil {
		t.Fatalf("WorkerModelsErr = %v, want none", a.WorkerModelsErr)
	}
	want := map[string]string{"research": "claude-haiku-5-5", "summary": "gpt-mini"}
	if len(a.WorkerModels) != len(want) {
		t.Fatalf("WorkerModels = %v, want %v", a.WorkerModels, want)
	}
	for role, model := range want {
		if a.WorkerModels[role] != model {
			t.Fatalf("WorkerModels[%q] = %q, want %q", role, a.WorkerModels[role], model)
		}
	}
}

func TestWorkerModelsRefusesEachMalformedLineWithItsLine(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		line   int
		reason WorkerModelsReason
	}{
		{name: "no equal sign", body: "research claude\n", line: 1, reason: WorkerModelsMissingSeparator},
		{name: "empty role", body: "ok=gpt-mini\n=gpt-mini\n", line: 2, reason: WorkerModelsInvalidRole},
		{name: "role with uppercase", body: "Prune=gpt-mini\n", line: 1, reason: WorkerModelsInvalidRole},
		{name: "role with underscore", body: "bad_underscore=gpt-mini\n", line: 1, reason: WorkerModelsInvalidRole},
		{name: "role starting with a digit", body: "\n2fast=gpt-mini\n", line: 2, reason: WorkerModelsInvalidRole},
		{name: "empty model", body: "research=\n", line: 1, reason: WorkerModelsInvalidModel},
		{name: "model with an equal sign", body: "research=a=b\n", line: 1, reason: WorkerModelsInvalidModel},
		{name: "model with a space", body: "research=gpt mini\n", line: 1, reason: WorkerModelsInvalidModel},
		{name: "duplicate role", body: "research=gpt-mini\nsummary=gpt-mini\nresearch=claude-haiku-5-5\n", line: 3, reason: WorkerModelsDuplicateRole},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertRefusesWorkerModels(t, tc.body, tc.line, tc.reason)
		})
	}
}

func assertRefusesWorkerModels(t *testing.T, body string, line int, reason WorkerModelsReason) {
	t.Helper()
	root := t.TempDir()
	s := NewStore(root)
	if _, err := s.Create(CreateSpec{Name: "lead", Soul: "x"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "lead", "worker-models"), []byte(body), 0o644); err != nil {
		t.Fatalf("write worker-models: %v", err)
	}
	a, ok := s.Get("lead")
	if !ok {
		t.Fatal("Get lead = !ok")
	}
	var refused *WorkerModelsError
	if !errors.As(a.WorkerModelsErr, &refused) {
		t.Fatalf("WorkerModelsErr = %v, want a WorkerModelsError", a.WorkerModelsErr)
	}
	if refused.Line != line || refused.Reason != reason {
		t.Fatalf("refused line %d reason %q, want line %d reason %q", refused.Line, refused.Reason, line, reason)
	}
	if a.WorkerModels != nil {
		t.Fatalf("WorkerModels = %v, want none when the file is refused", a.WorkerModels)
	}
}

func TestWorkerModelsAbsentYieldsNoRoles(t *testing.T) {
	root := t.TempDir()
	s := NewStore(root)
	if _, err := s.Create(CreateSpec{Name: "bare", Soul: "x"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	list, err := s.List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 1 || len(list[0].WorkerModels) != 0 || list[0].WorkerModelsErr != nil {
		t.Fatalf("absent worker-models = %v / %v, want no roles and no error", list[0].WorkerModels, list[0].WorkerModelsErr)
	}
}

func TestWorkerModelsUnreadableFileIsKeptOnTheAgent(t *testing.T) {
	root := t.TempDir()
	s := NewStore(root)
	if _, err := s.Create(CreateSpec{Name: "lead", Soul: "x"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := os.Mkdir(filepath.Join(root, "lead", "worker-models"), 0o755); err != nil {
		t.Fatalf("mkdir worker-models: %v", err)
	}
	a, ok := s.Get("lead")
	if !ok {
		t.Fatal("Get lead = !ok")
	}
	var unreadable *WorkerModelsError
	if !errors.As(a.WorkerModelsErr, &unreadable) || unreadable.Err == nil || unreadable.Line != 0 {
		t.Fatalf("WorkerModelsErr = %v, want an unreadable WorkerModelsError", a.WorkerModelsErr)
	}
	if a.WorkerModels != nil {
		t.Fatalf("WorkerModels = %v, want none when the file cannot be read", a.WorkerModels)
	}
}

func TestListReadsModelAndAccount(t *testing.T) {
	root := t.TempDir()
	s := NewStore(root)
	if _, err := s.Create(CreateSpec{Name: "a", Soul: "x"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "a", "model"), []byte("gpt-gateway\n"), 0o644); err != nil {
		t.Fatalf("write model: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "a", "account"), []byte("perso\n"), 0o644); err != nil {
		t.Fatalf("write account: %v", err)
	}
	list, err := s.List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("list = %+v", list)
	}
	if list[0].Model != "gpt-gateway" {
		t.Fatalf("List Model = %q, want gpt-gateway", list[0].Model)
	}
	if list[0].Account != "perso" {
		t.Fatalf("List Account = %q, want perso", list[0].Account)
	}
}

func TestUserBudgetFromEnv(t *testing.T) {
	cases := []struct {
		name string
		val  string
		want int
		ok   bool
	}{
		{"unset", "", 0, false},
		{"valid", "1200", 1200, true},
		{"zero", "0", 0, true},
		{"garbage", "abc", 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			get := func(string) string { return c.val }
			got, ok := UserBudgetFromEnv(get)
			if got != c.want || ok != c.ok {
				t.Fatalf("got (%d,%v) want (%d,%v)", got, ok, c.want, c.ok)
			}
		})
	}
}

func TestWorkerModelsDirectoryIsRefusedWithTheDirectorySentinel(t *testing.T) {
	store := NewStore(t.TempDir())
	created, err := store.Create(CreateSpec{Name: "scripter", Backend: "codex"})
	if err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	if err = os.Mkdir(filepath.Join(created.Home, workerModelsFile), 0o755); err != nil {
		t.Fatalf("make worker-models directory: %v", err)
	}
	got, ok := store.Get("scripter")
	if !ok || got.WorkerModelsErr == nil {
		t.Fatal("a worker-models directory must be refused")
	}
	if !errors.Is(got.WorkerModelsErr, ErrWorkerModelsIsDirectory) {
		t.Fatalf("refusal = %v, want the directory sentinel", got.WorkerModelsErr)
	}
}

func TestWorkerModelsDanglingSymlinkIsRefusedWithTheDanglingLinkSentinel(t *testing.T) {
	store := NewStore(t.TempDir())
	created, err := store.Create(CreateSpec{Name: "scripter", Backend: "codex"})
	if err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	if err = os.Symlink(filepath.Join(t.TempDir(), "absent"), filepath.Join(created.Home, workerModelsFile)); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symbolic link creation is not permitted in this Windows session: %v", err)
		}
		t.Fatalf("make dangling worker-models link: %v", err)
	}
	got, ok := store.Get("scripter")
	if !ok || got.WorkerModelsErr == nil {
		t.Fatal("a dangling worker-models link must be refused, not read as no roles")
	}
	if !errors.Is(got.WorkerModelsErr, ErrWorkerModelsDanglingLink) {
		t.Fatalf("refusal = %v, want the dangling link sentinel", got.WorkerModelsErr)
	}
}
