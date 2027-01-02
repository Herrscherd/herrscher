package agentlaunch

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

type countingBackend struct{ calls int }

func (b *countingBackend) Respond(context.Context, contracts.Prompt, func(backend.Event)) (string, error) {
	b.calls++
	return "ok", nil
}

func (b *countingBackend) Close() error { return nil }

func bridgeReply(t *testing.T, budgets bridge.Budgets, language string) (contracts.Event, int) {
	t.Helper()
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	input := make(chan contracts.Event, 2)
	input <- contracts.Event{Body: contracts.LanguageEvent{Language: language}}
	input <- contracts.Event{Body: contracts.InputEvent{Text: "hi"}}
	close(input)
	output := make(chan contracts.Event, 16)
	engine := &countingBackend{}
	session := bridge.Session{Channel: "chan", Dir: t.TempDir(), Budgets: budgets, Skills: bridge.Skills{Open: openSkills}}
	if err := bridge.RunUntilClosed(t.Context(), slog.New(slog.DiscardHandler), session, func(string) (backend.Backend, error) { return engine, nil }, nil, input, output); err != nil {
		t.Fatalf("a refused turn must not fail the bridge, got %v", err)
	}
	close(output)
	var last contracts.Event
	for event := range output {
		if event.Body.Type() == contracts.EventReply {
			last = event
		}
	}
	return last, engine.calls
}

func assertBudgetRefused(t *testing.T, budgets bridge.Budgets, language, want, hiddenPath string) {
	t.Helper()
	reply, calls := bridgeReply(t, budgets, language)
	if calls != 0 {
		t.Fatalf("a refused turn must not reach the backend, got %d calls", calls)
	}
	if !strings.Contains(eventview.Of(reply).Text, want) {
		t.Fatalf("reply = %q, want %q", eventview.Of(reply).Text, want)
	}
	if strings.Contains(eventview.Of(reply).Text, hiddenPath) {
		t.Fatalf("reply = %q, must not name the agents root to the channel", eventview.Of(reply).Text)
	}
	if eventview.Of(reply).Outcome != contracts.TurnFailed {
		t.Fatalf("the refusal must end the turn as failed, got outcome %q", eventview.Of(reply).Outcome)
	}
}

func storeAgentFile(t *testing.T, agentsRoot, name, file, content string) {
	t.Helper()
	dir := filepath.Join(agentsRoot, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func linkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}

func TestBridgeBudgetsFollowEachAgent(t *testing.T) {
	root := t.TempDir()
	storeAgentFile(t, root, "alpha", "skills-budget", `{"menuTokens":300,"expansionTokens":2000}`)
	storeAgentFile(t, root, "alpha", "memory-budget", `{"recallTokens":500}`)
	storeAgentFile(t, root, "beta", "skills-budget", `{"menuTokens":900}`)
	if err := os.MkdirAll(filepath.Join(root, "gamma"), 0o700); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		root   string
		skills bridge.SkillBudget
		recall int
	}{
		{name: "alpha", root: root, skills: bridge.SkillBudget{Menu: 300, Expansions: 2000}, recall: 500},
		{name: "beta", root: root, skills: bridge.SkillBudget{Menu: 900}},
		{name: "gamma", root: root},
		{name: "absent", root: root},
		{name: "alpha", root: filepath.Join(root, "no-agents")},
	}
	for _, tc := range cases {
		budgets := Budgets(tc.root, tc.name, nil)
		skillBudget, err := budgets.Skills()
		if err != nil || skillBudget != tc.skills {
			t.Fatalf("agent %q skills budget = %+v, %v, want %+v", tc.name, skillBudget, err, tc.skills)
		}
		recall, err := budgets.Memory()
		if err != nil || recall != tc.recall {
			t.Fatalf("agent %q memory budget = %d, %v, want %d", tc.name, recall, err, tc.recall)
		}
	}
}

func TestBridgeBudgetsAreOffWithoutAnAgent(t *testing.T) {
	budgets := Budgets(t.TempDir(), "", nil)
	if budgets.Skills != nil || budgets.Memory != nil || budgets.Agent != "" {
		t.Fatalf("no agent must mean no budget, got %+v", budgets)
	}
	reply, calls := bridgeReply(t, budgets, "en")
	if calls != 1 || eventview.Of(reply).Text != "ok" {
		t.Fatalf("a session without an agent must answer, got %q after %d calls", eventview.Of(reply).Text, calls)
	}
}

func TestStoredBudgetThatCannotBeReadRefusesTheTurnWithoutThePath(t *testing.T) {
	cases := []struct {
		name    string
		prepare func(t *testing.T, root string)
		agent   string
		key     string
	}{
		{name: "malformed", agent: "alpha", key: "file", prepare: func(t *testing.T, root string) {
			t.Helper()
			storeAgentFile(t, root, "alpha", "skills-budget", `{"menuToken":300}`)
			storeAgentFile(t, root, "alpha", "memory-budget", `{"recallToken":300}`)
		}},
		{name: "directory in place of the file", agent: "alpha", key: "file", prepare: func(t *testing.T, root string) {
			t.Helper()
			for _, file := range []string{"skills-budget", "memory-budget"} {
				if err := os.MkdirAll(filepath.Join(root, "alpha", file), 0o700); err != nil {
					t.Fatal(err)
				}
			}
		}},
		{name: "dangling file link", agent: "alpha", key: "file", prepare: func(t *testing.T, root string) {
			t.Helper()
			for _, file := range []string{"skills-budget", "memory-budget"} {
				linkOrSkip(t, filepath.Join(root, "gone", "budget.json"), filepath.Join(root, "alpha", file))
			}
		}},
		{name: "dangling agent home", agent: "alpha", key: "directory", prepare: func(t *testing.T, root string) {
			t.Helper()
			linkOrSkip(t, filepath.Join(root, "gone"), filepath.Join(root, "alpha"))
		}},
		{name: "dangling agents root", agent: "alpha", key: "directory", prepare: func(t *testing.T, root string) {
			t.Helper()
			linkOrSkip(t, filepath.Join(filepath.Dir(root), "gone"), root)
		}},
		{name: "invalid agent name", agent: "../escape", key: "lookup", prepare: func(*testing.T, string) {}},
	}
	texts := map[string]map[string][2]string{
		"file": {
			"en": {"The skills budget of agent alpha cannot be read", "The memory budget of agent alpha cannot be read"},
			"fr": {"Le budget des compétences de l'agent alpha est illisible", "Le budget de mémoire de l'agent alpha est illisible"},
		},
		"directory": {
			"en": {"The skills budget directory of agent alpha cannot be read", "The memory budget directory of agent alpha cannot be read"},
			"fr": {"Le répertoire du budget des compétences de l'agent alpha est illisible", "Le répertoire du budget de mémoire de l'agent alpha est illisible"},
		},
		"lookup": {
			"en": {"The skills budget cannot be read", "The memory budget cannot be read"},
			"fr": {"Le budget des compétences ne peut pas être lu", "Le budget de mémoire ne peut pas être lu"},
		},
	}
	for _, tc := range cases {
		for language, want := range texts[tc.key] {
			t.Run(tc.name+" "+language, func(t *testing.T) {
				parent := t.TempDir()
				root := filepath.Join(parent, "agents")
				tc.prepare(t, root)
				budgets := Budgets(root, tc.agent, nil)
				assertBudgetRefused(t, budgets, language, want[0], parent)
				budgets.Skills = nil
				assertBudgetRefused(t, budgets, language, want[1], parent)
			})
		}
	}
}

func TestStoredMemoryBudgetUnderTheNoticeRefusesTheTurn(t *testing.T) {
	root := t.TempDir()
	storeAgentFile(t, root, "ada", "memory-budget", `{"recallTokens":1}`)
	assertBudgetRefused(t, Budgets(root, "ada", nil), "en", "memory-budget", root)
}
