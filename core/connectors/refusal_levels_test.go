package connectors

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestAConnectionGrantAdmitsTheOperationsOfItsLevelAndRefusesTheLevelsAbove(t *testing.T) {
	operations := []struct {
		name     string
		required Access
	}{
		{string(opRead), AccessRead},
		{string(opWrite), AccessWrite},
		{"send", AccessSend},
	}
	grants := []struct {
		access Access
		name   string
	}{
		{AccessRead, "read"},
		{AccessWrite, "write"},
		{AccessSend, "send"},
	}
	for _, grant := range grants {
		for _, op := range operations {
			t.Run(grant.name+"/"+op.name, func(t *testing.T) {
				caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon", Worktree: t.TempDir()}
				_, service := fakeService(t, Instance{Name: testInstance, Kind: connectorstest.KindLinked, Agents: map[string]Access{"karamon": grant.access}})
				err := service.Admit(t.Context(), caller, Request{Operation: op.name, Target: testInstance, Paths: map[string]string{"path": "Neublox/a.md"}})
				_, denied := errors.AsType[*AccessDeniedError](err)
				wantRefused := !grant.access.Allows(op.required)
				if denied != wantRefused {
					t.Fatalf("grant %s on %s: denied = %v (err %v), want %v", grant.name, op.name, denied, err, wantRefused)
				}
			})
		}
	}
}

func TestAFolderRefusesAnyLevelOutsideItsFoldersWhateverTheGrant(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon", Worktree: t.TempDir()}
	_, service := fakeService(t, Instance{Name: testInstance, Kind: connectorstest.KindLinked, Folders: []string{"Neublox"}, Agents: map[string]Access{"karamon": AccessSend}})
	err := service.Admit(t.Context(), caller, Request{Operation: string(opRead), Target: testInstance, Paths: map[string]string{"path": "Private/diary.md"}})
	if !errors.Is(err, ErrOutsideFolders) {
		t.Fatalf("a send grant reading outside the folders: Admit = %v, want ErrOutsideFolders", err)
	}
	err = service.Admit(t.Context(), caller, Request{Operation: string(opRead), Target: testInstance, Paths: map[string]string{"path": "Neublox/a.md"}})
	if err != nil {
		t.Fatalf("a send grant reading inside the folders: Admit = %v, want it admitted", err)
	}
}

func TestARepositoryGrantRefusesTheLevelsAboveItAndNothingElse(t *testing.T) {
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	_, service := fakeService(t, repoConnection("forge", []string{"herrscherd/herrscher"}, map[string]Access{"karamon": AccessWrite}))
	for _, effect := range []contracts.Effect{contracts.EffectRead, contracts.EffectWrite} {
		if _, err := service.AdmitRepository(t.Context(), caller, "herrscherd/herrscher", effect); err != nil {
			t.Fatalf("effect %v under a write grant: AdmitRepository = %v, want admitted", effect, err)
		}
	}
	if _, err := service.AdmitRepository(t.Context(), caller, "herrscherd/herrscher", contracts.EffectSend); !errors.Is(err, ErrRepositoryRefused) {
		t.Fatalf("send under a write grant: AdmitRepository = %v, want ErrRepositoryRefused", err)
	}
}

func TestAnAdministerOperationIsAdmittedToTheOperatorAndRefusedUnderEveryGrant(t *testing.T) {
	grants := []struct {
		access Access
		name   string
	}{
		{AccessRead, "read"},
		{AccessWrite, "write"},
		{AccessSend, "send"},
	}
	request := Request{Operation: "purge", Target: testInstance, Paths: map[string]string{"path": "Neublox/a.md"}}
	for _, grant := range grants {
		t.Run(grant.name, func(t *testing.T) {
			caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon", Worktree: t.TempDir()}
			_, service := fakeService(t, Instance{Name: testInstance, Kind: connectorstest.KindLinked, Agents: map[string]Access{"karamon": grant.access}})
			if err := service.Admit(t.Context(), caller, request); !errors.Is(err, ErrOperatorOnly) {
				t.Fatalf("grant %s on an administer operation: Admit = %v, want ErrOperatorOnly", grant.name, err)
			}
			if err := service.Admit(t.Context(), Operator(), request); err != nil {
				t.Fatalf("the operator on an administer operation: Admit = %v, want it admitted", err)
			}
		})
	}
}
