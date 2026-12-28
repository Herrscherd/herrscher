package host

import (
	"errors"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestASessionIsRefusedABudgetAboveItsParent(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, session := range []state.Session{{Name: "lead", CostCap: 5, TokenCap: 1000}, {Name: "worker", Parent: "lead"}} {
		if err := store.AddSessionInSlot(session, nil); err != nil {
			t.Fatal(err)
		}
	}
	sessions := newSessionTable(tableNeeds{messages: clitext.NewMessages(), language: fixedLanguage(i18n.English)})
	spending := sessionstore.Spending{Store: store, Tallies: transcripts.NewCache(discardLogger()), Journals: t.TempDir()}
	budgets := newSessionBudget(store, sessions, spending, discardLogger())
	ask := func(limit, value string) error {
		return withinParentBudget(budgets, "lead", contracts.Input{Args: map[string]string{paramName: "worker", limit: value}})
	}
	if err := ask("cost-cap", "4"); err != nil {
		t.Fatalf("err = %v, want a cap below the parent's allowed", err)
	}
	refused, found := errors.AsType[*admission.DeniedError](ask("cost-cap", "6"))
	want := `herrscher: session "lead" may not set cost-cap of "worker" to 6: its parent "lead" is capped at 5, and a session never goes above its parent.`
	if !found || refused.Error() != want {
		t.Fatalf("refusal = %v, want %q", refused, want)
	}
	messages := clitext.NewMessages()
	if english, _ := messages.ErrorText(i18n.English, refused); english != want {
		t.Fatalf("in English = %q, want %q", english, want)
	}
	french, _ := messages.ErrorText(i18n.French, refused)
	if inFrench := `herrscher : la session « lead » ne peut pas fixer cost-cap de « worker » à 6 : son parent « lead » est plafonné à 5, et une session ne dépasse jamais son parent.`; french != inFrench {
		t.Fatalf("in French = %q, want %q", french, inFrench)
	}
	if err := ask("token-cap", "beaucoup"); err == nil {
		t.Fatal("a cap that cannot be read was let through")
	}
}
