package host

import (
	"errors"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/settings"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func requireFrenchRefusal(t *testing.T, err error, want string) {
	t.Helper()
	if _, denied := errors.AsType[*admission.DeniedError](err); !denied {
		t.Fatalf("err = %v, want a refusal", err)
	}
	if french, _ := clitext.NewMessages().ErrorText(i18n.French, err); french != want {
		t.Fatalf("in French = %q, want %q", french, want)
	}
}

func TestASessionThatNamesAnotherInApproveRuleIsRefusedInFrench(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, session := range []state.Session{{Name: "lead"}, {Name: "worker", Parent: "lead"}} {
		if err := store.AddSessionInSlot(session, nil); err != nil {
			t.Fatal(err)
		}
	}
	sessions := approvedSessions{store: store}
	if err := sessions.CheckReach("lead", "worker"); err != nil {
		t.Fatalf("err = %v, want a delegated session within reach", err)
	}
	requireFrenchRefusal(t, sessions.CheckReach("worker", "lead"),
		"herrscher : `approve rule` désigne la session « lead », et vous êtes la session « worker ». Une session n'atteint qu'elle-même et les sessions qu'elle a déléguées, rien d'autre.")
}

func TestASessionThatWritesASecretIsRefusedInFrench(t *testing.T) {
	door := &frontDoor{}
	err := door.guardSessionCall(t.Context(), "worker", []string{"env", "set"}, contracts.Input{Args: map[string]string{paramKey: "OAK_TOKEN"}}, nil)
	if !errors.Is(err, settings.ErrSecretFromSession) {
		t.Fatalf("err = %v, want the refusal of a secret", err)
	}
	requireFrenchRefusal(t, err, "une session n'écrit jamais un secret ni une variable qu'elle ne peut pas relire : demandez à l'opérateur avec `env request`")
}
