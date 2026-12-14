package manager

import (
	"context"
	"encoding/json"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

type profileShowJSON struct {
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	Color           string   `json:"color"`
	Avatar          string   `json:"avatar"`
	Language        string   `json:"language"`
	Model           string   `json:"model"`
	Host            string   `json:"host"`
	Account         string   `json:"account"`
	AccountFallback string   `json:"accountFallback"`
	FallbackVendor  string   `json:"fallbackVendor"`
	FallbackModel   string   `json:"fallbackModel"`
	SessionCost     float64  `json:"sessionCostBudget"`
	Default         bool     `json:"default"`
	Tags            []string `json:"tags"`
	MemoryBudget    struct {
		RecallTokens int `json:"recallTokens"`
	} `json:"memoryBudget"`
	SkillsBudget struct {
		MenuTokens      int `json:"menuTokens"`
		ExpansionTokens int `json:"expansionTokens"`
	} `json:"skillsBudget"`
}

func showProfile(t *testing.T, h *Handler, name string) profileShowJSON {
	t.Helper()
	out, err := cli.Plain(h.agentShowRun(context.Background(), contracts.Input{Args: map[string]string{"name": name}, JSON: true}))
	if err != nil {
		t.Fatalf("show %s: %v", name, err)
	}
	var got profileShowJSON
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("show %s is not JSON: %v\n%s", name, err, out)
	}
	return got
}

func setField(run func(context.Context, contracts.Input) (contracts.Result, error), value string) error {
	_, err := run(context.Background(), args("name", "rin", "value", value))
	return err
}

func TestAgentProfileFieldsAreSetAndReadBackAsJSON(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	steps := []struct {
		run   func(context.Context, contracts.Input) (contracts.Result, error)
		value string
	}{
		{h.agentSetFieldRun("description", h.agents.SetDescription), "Relecteur des PR"},
		{h.agentSetFieldRun("color", h.agents.SetColor), "#A1B2C3"},
		{h.agentSetFieldRun("avatar", h.agents.SetAvatar), "owl"},
		{h.agentSetFieldRun("language", h.agents.SetLanguage), "fr"},
		{h.agentSetFieldRun("tags", h.setTags), "role:reviewer, team:core"},
		{h.agentSetFieldRun("model", h.agents.SetModel), "gum-5.6"},
		{h.agentSetFieldRun("host", h.agents.SetHost), "vps-1"},
		{h.agentSetFieldRun("account", h.agents.SetAccount), "perso"},
	}
	for _, step := range steps {
		if err := setField(step.run, step.value); err != nil {
			t.Fatalf("set %q: %v", step.value, err)
		}
	}
	got := showProfile(t, h, "rin")
	want := profileShowJSON{Name: "rin", Description: "Relecteur des PR", Color: "#A1B2C3", Avatar: "owl", Language: "fr", Model: "gum-5.6", Host: "vps-1", Account: "perso"}
	if got.Name != want.Name || got.Description != want.Description || got.Color != want.Color || got.Avatar != want.Avatar ||
		got.Language != want.Language || got.Model != want.Model || got.Host != want.Host || got.Account != want.Account {
		t.Fatalf("profile = %+v, want %+v", got, want)
	}
	if len(got.Tags) != 2 || got.Tags[0] != "role:reviewer" || got.Tags[1] != "team:core" {
		t.Fatalf("tags = %v, want [role:reviewer team:core]", got.Tags)
	}
}

func TestAgentSetColorRefusesANonHexValueAndKeepsThePreviousOne(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	color := h.agentSetFieldRun("color", h.agents.SetColor)
	if err := setField(color, "#112233"); err != nil {
		t.Fatalf("set color: %v", err)
	}
	if err := setField(color, "red"); err == nil {
		t.Fatal("set color red: want refusal")
	}
	if got := showProfile(t, h, "rin").Color; got != "#112233" {
		t.Fatalf("color = %q, want the previous #112233", got)
	}
}

func TestAgentRenameMovesTheAgentWhenNoBotTokenIsHeld(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	if _, err := h.agentRenameRun(context.Background(), args("name", "rin", "new-name", "ren")); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if _, ok := h.agents.Get("rin"); ok {
		t.Fatal("rin still exists after rename")
	}
	if got := showProfile(t, h, "ren").Name; got != "ren" {
		t.Fatalf("renamed agent name = %q, want ren", got)
	}
}

func TestAgentRenameIsRefusedWhileABotTokenIsHeld(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	h.SetGatewayAdmins(map[string]contracts.ChannelAdmin{"chat": nil})
	h.SetBotTokens(fakeBotTokens{"chat": {"rin"}})
	createRin(t, h)
	if _, err := h.agentRenameRun(context.Background(), args("name", "rin", "new-name", "ren")); err == nil {
		t.Fatal("rename with a bot token: want refusal")
	}
	if _, ok := h.agents.Get("rin"); !ok {
		t.Fatal("rin disappeared after a refused rename")
	}
}

func TestAgentDeleteIsRefusedWhileABotTokenIsHeld(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	h.SetGatewayAdmins(map[string]contracts.ChannelAdmin{"chat": nil})
	h.SetBotTokens(fakeBotTokens{"chat": {"rin"}})
	createRin(t, h)
	if _, err := h.agentDeleteRun(context.Background(), args("name", "rin")); err == nil {
		t.Fatal("delete with a bot token: want refusal")
	}
	if _, ok := h.agents.Get("rin"); !ok {
		t.Fatal("rin disappeared after a refused delete")
	}
}

func TestAgentDeleteRemovesTheAgent(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	if _, err := h.agentDeleteRun(context.Background(), args("name", "rin")); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, ok := h.agents.Get("rin"); ok {
		t.Fatal("rin still exists after delete")
	}
}

func TestAgentSetBudgetWritesOnlyTheGivenFlags(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	if _, err := h.agentSetBudgetRun(context.Background(), args("name", "rin", "skills-menu", "300", "skills-expansion", "2000")); err != nil {
		t.Fatalf("set budget: %v", err)
	}
	if _, err := h.agentSetBudgetRun(context.Background(), args("name", "rin", "memory-recall", "500")); err != nil {
		t.Fatalf("set memory budget: %v", err)
	}
	got := showProfile(t, h, "rin")
	if got.MemoryBudget.RecallTokens != 500 || got.SkillsBudget.MenuTokens != 300 || got.SkillsBudget.ExpansionTokens != 2000 {
		t.Fatalf("budgets = memory %+v skills %+v, want recall 500 menu 300 expansion 2000", got.MemoryBudget, got.SkillsBudget)
	}
}

func TestAgentSetBudgetRefusesANegativeOrNonNumericValue(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	for _, value := range []string{"-1", "many"} {
		if _, err := h.agentSetBudgetRun(context.Background(), args("name", "rin", "memory-recall", value)); err == nil {
			t.Fatalf("memory-recall %q: want refusal", value)
		}
	}
}

func TestAgentSetDefaultMarksTheAgentAndClears(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	if _, err := h.agentSetDefaultRun(context.Background(), args("name", "rin")); err != nil {
		t.Fatalf("set default: %v", err)
	}
	if !showProfile(t, h, "rin").Default {
		t.Fatal("rin is not marked default after set-default")
	}
	if _, err := h.agentSetDefaultRun(context.Background(), args()); err != nil {
		t.Fatalf("clear default: %v", err)
	}
	if showProfile(t, h, "rin").Default {
		t.Fatal("rin still marked default after clearing")
	}
}

func TestAgentSetDefaultRefusesAnUnknownAgent(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	if _, err := h.agentSetDefaultRun(context.Background(), args("name", "nope")); err == nil {
		t.Fatal("set default on an unknown agent: want refusal")
	}
}

func TestAgentSetFallbackOffSkipsTheAccountBalancing(t *testing.T) {
	h, fallback, st := newFallbackHandler(t, spentDefaultWork(), readOf("perso", 10))
	if _, err := h.agents.Create(agent.CreateSpec{Name: "rin", Backend: "banyan"}); err != nil {
		t.Fatal(err)
	}
	if err := h.agents.SetAccountFallback("rin", agent.SwitchOff); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionCreateRun(t.Context(), args("name", "fresh", "vendor", "banyan", "agent", "rin")); err != nil {
		t.Fatal(err)
	}
	sess, ok := st.FindSession("fresh")
	if !ok || sess.Account != "" {
		t.Fatalf("session account = %q (found %v), want the daemon default kept", sess.Account, ok)
	}
	if len(fallback.balanced) != 0 {
		t.Fatalf("balanced %v, want no balancing for an agent with fallback off", fallback.balanced)
	}
}

func TestDefaultAgentAccountIsUsedWhenNoAgentIsGiven(t *testing.T) {
	h, _, st := newFallbackHandler(t, readOf("work", 10), readOf("perso", 10))
	if _, err := h.agents.Create(agent.CreateSpec{Name: "rin", Backend: "banyan"}); err != nil {
		t.Fatal(err)
	}
	if err := h.agents.SetAccount("rin", "perso"); err != nil {
		t.Fatal(err)
	}
	if err := h.agents.SetDefault("rin"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(t.Context(), args("name", "fresh", "vendor", "banyan")); err != nil {
		t.Fatal(err)
	}
	sess, ok := st.FindSession("fresh")
	if !ok || sess.Account != "perso" {
		t.Fatalf("session account = %q (found %v), want the default agent's perso", sess.Account, ok)
	}
}

func TestAgentListJSONCarriesTheProfileFields(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	if err := h.agents.SetDescription("rin", "Relecteur"); err != nil {
		t.Fatal(err)
	}
	if err := h.agents.SetDefault("rin"); err != nil {
		t.Fatal(err)
	}
	out, err := cli.Plain(h.agentListRun(context.Background(), contracts.Input{JSON: true}))
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var rows []profileShowJSON
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("list is not JSON: %v\n%s", err, out)
	}
	if len(rows) != 1 || rows[0].Description != "Relecteur" || !rows[0].Default || rows[0].AccountFallback != "inherit" {
		t.Fatalf("list rows = %+v, want rin with description, default and inherit fallback", rows)
	}
}
