package manager

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAgentSetBudgetWritesNothingWhenAValueIsRefused(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	if _, err := h.agentSetBudgetRun(context.Background(), args("name", "rin", "memory-recall", "900")); err != nil {
		t.Fatalf("set memory budget: %v", err)
	}
	if _, err := h.agentSetBudgetRun(context.Background(), args("name", "rin", "memory-recall", "500", "skills-menu", "many")); err == nil {
		t.Fatal("set-budget with a non-numeric skills value: want refusal")
	}
	if got := showProfile(t, h, "rin").MemoryBudget.RecallTokens; got != 900 {
		t.Fatalf("memory recall after a refused set-budget = %d, want 900 untouched", got)
	}
}

func TestAgentSetBudgetStoresTheSessionCostDefault(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	if _, err := h.agentSetBudgetRun(context.Background(), args("name", "rin", "session-cost", "3")); err != nil {
		t.Fatalf("set session cost: %v", err)
	}
	if got := showProfile(t, h, "rin").SessionCost; got != 3 {
		t.Fatalf("session cost = %v, want 3", got)
	}
	if _, err := h.agentSetBudgetRun(context.Background(), args("name", "rin", "session-cost", "-1")); err == nil {
		t.Fatal("negative session cost: want refusal")
	}
	if got := showProfile(t, h, "rin").SessionCost; got != 3 {
		t.Fatalf("session cost after a refusal = %v, want 3 untouched", got)
	}
}

func TestAgentSetMemoryBudgetTakesTheMemoryAndSkillsFlags(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	if _, err := h.agentSetBudgetRun(context.Background(), args("name", "rin", "memory-recall", "400", "skills-menu", "250")); err != nil {
		t.Fatalf("set-memory-budget: %v", err)
	}
	got := showProfile(t, h, "rin")
	if got.MemoryBudget.RecallTokens != 400 || got.SkillsBudget.MenuTokens != 250 {
		t.Fatalf("budgets = memory %+v skills %+v, want recall 400 menu 250", got.MemoryBudget, got.SkillsBudget)
	}
}

func TestAgentSetFallbackTakesAModelAndOffClearsIt(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	run := h.agentSetFieldRun("account-fallback", h.setFallback)
	if err := setField(run, "rin", "grok-4"); err != nil {
		t.Fatalf("set-fallback grok-4: %v", err)
	}
	if got := showProfile(t, h, "rin").FallbackModel; got != "grok-4" {
		t.Fatalf("fallback model = %q, want grok-4", got)
	}
	if err := setField(run, "rin", "off"); err != nil {
		t.Fatalf("set-fallback off: %v", err)
	}
	got := showProfile(t, h, "rin")
	if got.FallbackModel != "" || got.AccountFallback != "off" {
		t.Fatalf("after off: model %q account fallback %q, want no model and off", got.FallbackModel, got.AccountFallback)
	}
}

func TestAgentDeleteWarnsAboutSessionsThatKeepItsName(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	createRin(t, h)
	if err := st.AddSession(state.Session{Name: "work", Agent: "rin"}); err != nil {
		t.Fatalf("add session: %v", err)
	}
	res, err := h.agentDeleteRun(context.Background(), args("name", "rin"))
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if text := strings.TrimSpace(textOf(res)); !strings.Contains(text, "work") {
		t.Fatalf("delete reply %q does not list the session that keeps the name", text)
	}
	if _, ok := st.FindSession("work"); !ok {
		t.Fatal("delete stopped or removed the linked session; it must be left alone")
	}
}

func TestAgentRenameWithoutNewNameReportsTheMissingNewName(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	_, err := h.agentRenameRun(context.Background(), args("name", "rin"))
	if !errors.Is(err, ErrMissingNewName) {
		t.Fatalf("rename without new-name: err = %v, want ErrMissingNewName", err)
	}
}

func TestAgentRenameIsRefusedForAStoredTokenOfAStoppedGateway(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	h.SetBotTokens(fakeBotTokens{"chat": {"rin"}})
	createRin(t, h)
	if _, err := h.agentRenameRun(context.Background(), args("name", "rin", "new-name", "ren")); err == nil {
		t.Fatal("rename with a stored token of a stopped gateway: want refusal")
	}
	if _, ok := h.agents.Get("rin"); !ok {
		t.Fatal("rin disappeared after a refused rename")
	}
}

func TestAgentDeleteIsRefusedForAStoredTokenOfAStoppedGateway(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	h.SetBotTokens(fakeBotTokens{"chat": {"rin"}})
	createRin(t, h)
	if _, err := h.agentDeleteRun(context.Background(), args("name", "rin")); err == nil {
		t.Fatal("delete with a stored token of a stopped gateway: want refusal")
	}
	if _, ok := h.agents.Get("rin"); !ok {
		t.Fatal("rin disappeared after a refused delete")
	}
}

type danglingDefaultStore struct {
	*agent.Store
}

func (danglingDefaultStore) Default() (string, error) { return "ghost", nil }

func TestDefaultAgentIgnoresADanglingDefault(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	h.agents = danglingDefaultStore{Store: h.agents.(*agent.Store)}
	name, err := h.defaultAgent()
	if err != nil {
		t.Fatalf("defaultAgent: %v", err)
	}
	if name != "" {
		t.Fatalf("defaultAgent = %q, want the dangling default treated as absent", name)
	}
}

func TestAgentSetHostRefusesAnUnknownHost(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	h.SetKnownHost(func(name string) bool { return name == "vps-1" })
	createRin(t, h)
	run := h.agentSetFieldRun("host", h.setHost)
	if err := setField(run, "rin", "vps-9"); err == nil {
		t.Fatal("set-host to an unknown host: want refusal")
	}
	if got := showProfile(t, h, "rin").Host; got != "" {
		t.Fatalf("host after a refused set-host = %q, want unchanged", got)
	}
	if err := setField(run, "rin", "vps-1"); err != nil {
		t.Fatalf("set-host to a known host: %v", err)
	}
}

func TestAgentSetAccountRefusesAnUnknownAccount(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	h.validateAccount = func(vendor, profile string) error {
		if profile == "perso" {
			return nil
		}
		return errors.New("unknown account")
	}
	if _, err := h.agents.Create(agent.CreateSpec{Name: "rin", Backend: "banyan"}); err != nil {
		t.Fatal(err)
	}
	run := h.agentSetFieldRun("account", h.setAccount)
	if err := setField(run, "rin", "nope"); err == nil {
		t.Fatal("set-account to an unknown account: want refusal")
	}
	if got := showProfile(t, h, "rin").Account; got != "" {
		t.Fatalf("account after a refused set-account = %q, want unchanged", got)
	}
	if err := setField(run, "rin", "perso"); err != nil {
		t.Fatalf("set-account to a known account: %v", err)
	}
}

func textOf(res contracts.Result) string {
	text, _ := res.Data().(string)
	return text
}
