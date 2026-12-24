package connectors

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func repoConnection(name string, repos []string, agents map[string]Access) Instance {
	return Instance{Name: name, Kind: connectorstest.KindLinked, Folders: repos, Agents: agents}
}

func TestAnAgentReachesARepositoryAtTheLevelItHoldsOnTheConnectionCoveringIt(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(t, repoConnection("forge", []string{"Herrscherd/Herrscher"}, map[string]Access{"karamon": AccessRead}))
	instance, err := service.AdmitRepository(t.Context(), caller, "herrscherd/herrscher", contracts.EffectRead)
	if err != nil {
		t.Fatalf("a read of the covered repository under a read grant: AdmitRepository = %v, want it admitted", err)
	}
	if instance.Name != "forge" {
		t.Fatalf("admitted connection = %q, want forge", instance.Name)
	}
}

func TestAnAgentIsRefusedTheLevelAboveTheOneItHoldsOnARepository(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(t, repoConnection("forge", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessRead}))
	for _, effect := range []contracts.Effect{contracts.EffectWrite, contracts.EffectSend} {
		if _, err := service.AdmitRepository(t.Context(), caller, "herrscherd/herrscher", effect); !errors.Is(err, ErrRepositoryRefused) {
			t.Fatalf("effect %v under a read grant: AdmitRepository = %v, want ErrRepositoryRefused", effect, err)
		}
	}
}

func TestAnAgentIsRefusedAnotherRepositoryThroughTheSameConnection(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(t, repoConnection("forge", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessSend}))
	if _, err := service.AdmitRepository(t.Context(), caller, "herrscherd/other", contracts.EffectRead); !errors.Is(err, ErrRepositoryRefused) {
		t.Fatalf("a repository the connection does not cover: AdmitRepository = %v, want ErrRepositoryRefused", err)
	}
}

func TestARepositoryNamedInAnyCaseIsTheSameRepository(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(t, repoConnection("forge", []string{"Herrscherd/Herrscher"}, map[string]Access{"karamon": AccessRead}))
	for _, spelled := range []string{"HERRSCHERD/HERRSCHER", "herrscherd/Herrscher", "Herrscherd/herrscher"} {
		if _, err := service.AdmitRepository(t.Context(), caller, spelled, contracts.EffectRead); err != nil {
			t.Fatalf("AdmitRepository(%q) = %v, want the covered repository admitted", spelled, err)
		}
	}
}

func TestMalformedRepositoryNamesAreRefusedBeforeAnyConnectionIsRead(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(t, repoConnection("forge", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessSend}))
	for _, bad := range []string{
		"", "herrscher", "herrscherd", "herrscherd/", "/herrscher", "herrscherd/herrscher/x",
		"herrscherd/herrscher/..", "herrscherd/../herrscher", "herrscherd/..", "herrscherd/.", "./herrscher",
		"herrscherd//herrscher", `herrscherd\herrscher`, "herrscherd/herrscher%2f..", "herrscherd/*",
		"herrscherd/herrscher ", " herrscherd/herrscher", "herrscherd/herrscher\x00", "herrscherd/her..scher",
		"herrscherd/herrscher?x=1", "herrscherd/herrscher#main", "-herrscherd/herrscher",
		"herrscherd/\u212Aerrscher", "\u212Aerrscherd/herrscher",
	} {
		if _, err := service.AdmitRepository(t.Context(), caller, bad, contracts.EffectRead); !errors.Is(err, ErrRepositoryMalformed) {
			t.Fatalf("AdmitRepository(%q) = %v, want ErrRepositoryMalformed", bad, err)
		}
	}
}

func TestANonASCIIRepositoryNameIsRefusedEvenWhenItsLowercaseIsCovered(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(t, repoConnection("forge", []string{"herrscherd/keeper"}, map[string]Access{"karamon": AccessRead}))
	for _, spelled := range []string{"herrscherd/\u212Aeeper", "Herrscherd/\u212AEEPER"} {
		if _, err := service.AdmitRepository(t.Context(), caller, spelled, contracts.EffectRead); !errors.Is(err, ErrRepositoryMalformed) {
			t.Fatalf("AdmitRepository(%q) = %v, want ErrRepositoryMalformed", spelled, err)
		}
	}
}

func TestAnAgentIsRefusedAnAdminOperationOnARepositoryWhateverItsLevel(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	for _, grant := range []Access{AccessNone, AccessRead, AccessWrite, AccessSend} {
		_, service := fakeService(t, repoConnection("forge", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": grant}))
		if _, err := service.AdmitRepository(t.Context(), caller, "herrscherd/herrscher", contracts.EffectAdmin); !errors.Is(err, ErrOperatorOnly) {
			t.Fatalf("admin effect under a %s grant: AdmitRepository = %v, want ErrOperatorOnly", grant, err)
		}
	}
}

func TestAMalformedStoredRepositoryMatchesNothing(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(t, repoConnection("forge", []string{"herrscherd/*", "herrscherd/../herrscher"}, map[string]Access{"karamon": AccessSend}))
	for _, repo := range []string{"herrscherd/herrscher", "herrscherd/other"} {
		if _, err := service.AdmitRepository(t.Context(), caller, repo, contracts.EffectRead); !errors.Is(err, ErrRepositoryRefused) {
			t.Fatalf("AdmitRepository(%q) through a connection holding only malformed folders = %v, want ErrRepositoryRefused", repo, err)
		}
	}
}

func TestAConnectionWithNoRepositoryCoversNothing(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(t, repoConnection("forge", nil, map[string]Access{"karamon": AccessSend}))
	if _, err := service.AdmitRepository(t.Context(), caller, "herrscherd/herrscher", contracts.EffectRead); !errors.Is(err, ErrRepositoryRefused) {
		t.Fatalf("a connection with no repository: AdmitRepository = %v, want ErrRepositoryRefused", err)
	}
}

func TestAnUnknownAndAForbiddenRepositoryGiveTheSameRefusal(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(t, repoConnection("forge", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessRead}))
	_, forbidden := service.AdmitRepository(t.Context(), caller, "herrscherd/secret", contracts.EffectRead)
	_, unknown := service.AdmitRepository(t.Context(), caller, "nobody/absent", contracts.EffectRead)
	if !errors.Is(forbidden, ErrRepositoryRefused) || !errors.Is(unknown, ErrRepositoryRefused) {
		t.Fatalf("forbidden = %v, unknown = %v, want the same ErrRepositoryRefused", forbidden, unknown)
	}
	if forbidden.Error() != unknown.Error() {
		t.Fatalf("the two refusals differ: %q and %q, so the first reveals a repository the agent cannot see", forbidden, unknown)
	}
}

func TestAnotherConnectionCoveringTheRepositoryAdmitsTheLevelItGives(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(
		t,
		repoConnection("reader", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessRead}),
		repoConnection("writer", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessWrite}),
	)
	instance, err := service.AdmitRepository(t.Context(), caller, "herrscherd/herrscher", contracts.EffectWrite)
	if err != nil || instance.Name != "writer" {
		t.Fatalf("a write with a read connection and a write connection on the repository: instance = %q, err = %v, want writer", instance.Name, err)
	}
}

func TestASessionNeverAdmitsAnAdminEffectOnARepository(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(t, repoConnection("forge", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessSend}))
	if _, err := service.AdmitRepository(t.Context(), caller, "herrscherd/herrscher", contracts.EffectAdmin); !errors.Is(err, ErrOperatorOnly) {
		t.Fatalf("an admin effect for a session: AdmitRepository = %v, want ErrOperatorOnly", err)
	}
}

func TestASessionWithoutAPersistedIdentityReachesNoRepository(t *testing.T) {
	caller := Caller{Session: "s1", Agent: "karamon"}
	_, service := fakeService(t, repoConnection("forge", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessSend}))
	if _, err := service.AdmitRepository(t.Context(), caller, "herrscherd/herrscher", contracts.EffectRead); !errors.Is(err, ErrNoIncarnation) {
		t.Fatalf("a session with no incarnation: AdmitRepository = %v, want ErrNoIncarnation", err)
	}
}

func TestTheOperatorReachesARepositoryOnlyThroughAConnectionCoveringIt(t *testing.T) {
	_, service := fakeService(t, repoConnection("forge", []string{"herrscherd/herrscher"}, nil))
	if _, err := service.AdmitRepository(t.Context(), Operator(), "herrscherd/herrscher", contracts.EffectWrite); err != nil {
		t.Fatalf("the operator on a covered repository: AdmitRepository = %v, want it admitted", err)
	}
	if _, err := service.AdmitRepository(t.Context(), Operator(), "herrscherd/other", contracts.EffectRead); !errors.Is(err, ErrRepositoryRefused) {
		t.Fatalf("the operator on an uncovered repository: AdmitRepository = %v, want ErrRepositoryRefused", err)
	}
}

func TestARefusedRepositoryIsJournalledWithTheRepositoryAsAsked(t *testing.T) {
	_, service := fakeService(t)
	caller := Caller{Session: "s1", Incarnation: "s1", Agent: "karamon", Worktree: t.TempDir()}
	if _, err := service.AdmitRepository(t.Context(), caller, "Herrscherd/Other", contracts.EffectRead); !errors.Is(err, ErrRepositoryRefused) {
		t.Fatalf("AdmitRepository = %v, want ErrRepositoryRefused", err)
	}
	log, err := service.Log(Filter{Session: "s1", Incarnation: "s1"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(log.Entries) != 1 {
		t.Fatalf("journal holds %d entries, want the refusal", len(log.Entries))
	}
	entry := log.Entries[0]
	if entry.Op != opRepository || entry.Outcome != OutcomeRefused || entry.Path != "Herrscherd/Other" {
		t.Fatalf("journal entry = %+v, want a refused repository entry naming Herrscherd/Other as asked", entry)
	}
}
