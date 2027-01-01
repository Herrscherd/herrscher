package host

import (
	"context"
	"io/fs"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/coordinationview"
)

func leadForRoles() state.Session {
	lead := leadSession()
	lead.Person = authz.LocalPersonID
	return lead
}

func roleWorld(lifecycle coordinationview.Lifecycle, target agent.Agent) *coordinationWorld {
	world := newCoordinationWorld(lifecycle, leadForRoles())
	world.hire(target)
	return world
}

func TestDelegateAsRoleRefusesEachMalformedWorkerModelsLineInBothLanguages(t *testing.T) {
	cases := []struct {
		reason agent.WorkerModelsReason
		en     string
		fr     string
	}{
		{agent.WorkerModelsMissingSeparator, "worker-models of agent scripter, line 2: expected role=model", "worker-models de l'agent scripter, ligne 2 : attendu rôle=modèle"},
		{agent.WorkerModelsInvalidRole, "worker-models of agent scripter, line 2: a role is lowercase", "worker-models de l'agent scripter, ligne 2 : un rôle est fait de minuscules"},
		{agent.WorkerModelsInvalidModel, "worker-models of agent scripter, line 2: the model is missing", "worker-models de l'agent scripter, ligne 2 : le modèle est absent"},
		{agent.WorkerModelsDuplicateRole, "worker-models of agent scripter, line 2: this role is already set above", "worker-models de l'agent scripter, ligne 2 : ce rôle est déjà défini plus haut"},
	}
	for _, tc := range cases {
		lifecycle := &fakeLifecycle{}
		target := agent.Agent{
			Name:            "scripter",
			Backend:         "cedar",
			WorkerModelsErr: &agent.WorkerModelsError{Path: "worker-models", Line: 2, Reason: tc.reason},
		}
		world := roleWorld(lifecycle, target)

		_, err := world.coordinator().Delegate(t.Context(), gateway.DelegateRequest{
			FromSession: "lead", ToAgent: "scripter/research", Task: "lis",
		})
		if err == nil {
			t.Fatalf("reason %s must refuse the delegation", tc.reason)
		}
		if lifecycle.created != 0 || len(world.journal.events) != 0 {
			t.Fatalf("reason %s must create nothing: created %d events %v", tc.reason, lifecycle.created, world.journal.events)
		}
		if got := errortext.Of(clitext.NewMessages(), i18n.English, err); !strings.Contains(got, tc.en) {
			t.Fatalf("English error for %s = %q, want it to contain %q", tc.reason, got, tc.en)
		}
		if got := errortext.Of(clitext.NewMessages(), i18n.French, err); !strings.Contains(got, tc.fr) {
			t.Fatalf("French error for %s = %q, want it to contain %q", tc.reason, got, tc.fr)
		}
	}
}

func TestDelegateAsRoleRefusesAnUnreadableWorkerModelsWithItsCause(t *testing.T) {
	lifecycle := &fakeLifecycle{}
	target := agent.Agent{
		Name:            "scripter",
		Backend:         "cedar",
		WorkerModelsErr: &agent.WorkerModelsError{Path: "worker-models", Err: &fs.PathError{Op: "open", Path: "worker-models", Err: fs.ErrPermission}},
	}
	world := roleWorld(lifecycle, target)

	_, err := world.coordinator().Delegate(t.Context(), gateway.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter/research", Task: "lis",
	})
	if err == nil {
		t.Fatal("an unreadable worker-models file must refuse the role delegation")
	}
	if lifecycle.created != 0 || len(world.journal.events) != 0 {
		t.Fatalf("unreadable roles must create nothing: created %d events %v", lifecycle.created, world.journal.events)
	}
	if got := errortext.Of(clitext.NewMessages(), i18n.English, err); !strings.Contains(got, "worker-models of agent scripter cannot be read: permission denied") {
		t.Fatalf("English error does not name the agent and cause: %q", got)
	}
	if got := errortext.Of(clitext.NewMessages(), i18n.French, err); !strings.Contains(got, "worker-models de l'agent scripter ne se lit pas : permission refusée") {
		t.Fatalf("French error does not name the agent and cause: %q", got)
	}
}

func TestRoleModelRefusedByValidateModelChoiceCreatesNothing(t *testing.T) {
	registerPlugins(t, fakePlugins())
	models := listedModels(t, fakePlugins())
	created := 0
	h := hubRunning(t, []string{nsSession, "create"}, func(ctx context.Context, in command.Input) (contracts.Result, error) {
		if err := models.CheckChoice(ctx, plugin.Default.Backends(), in.Args["vendor"], in.Args["model"]); err != nil {
			return contracts.Result{}, err
		}
		created++
		return contracts.DataResult(in.Args["name"]), nil
	})
	world := roleWorld(h, agent.Agent{Name: "scripter", Backend: "beta", WorkerModels: map[string]string{"research": "a-native"}})

	_, err := world.coordinator().Delegate(t.Context(), gateway.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter/research", Task: "lis",
	})
	if err == nil {
		t.Fatal("a role model of another backend must be refused")
	}
	if created != 0 || len(world.journal.events) != 0 {
		t.Fatalf("refused role must create no session: created %d events %v", created, world.journal.events)
	}
	if got := errortext.Of(clitext.NewMessages(), i18n.English, err); !strings.Contains(got, `model "a-native" belongs to backend "alpha"`) {
		t.Fatalf("English error does not name the owner backend: %q", got)
	}
	if got := errortext.Of(clitext.NewMessages(), i18n.French, err); !strings.Contains(got, "le modèle « a-native » appartient au backend « alpha »") {
		t.Fatalf("French error does not name the owner backend: %q", got)
	}
}

func TestRoleModelReachesSessionCreationThroughTheHub(t *testing.T) {
	var got command.Input
	h := hubWith(t, []string{nsSession, "create"}, &got)

	_, err := h.CreateCoordinated(context.Background(), gateway.CreateSession{Name: "lead-scripter", Agent: "scripter", Parent: "lead"}, "cedar", "gum-mini")
	if err != nil {
		t.Fatalf("create coordinated: %v", err)
	}
	if got.Args["vendor"] != "cedar" || got.Args["model"] != "gum-mini" {
		t.Fatalf("session creation args vendor/model = %q/%q, want cedar/gum-mini", got.Args["vendor"], got.Args["model"])
	}
}

func TestDelegatedRoleWorkerCarriesItsModelThroughTheRealHub(t *testing.T) {
	var got command.Input
	h := hubWith(t, []string{nsSession, "create"}, &got)
	world := roleWorld(h, agent.Agent{Name: "scripter", Backend: "cedar", WorkerModels: map[string]string{"research": "gum-mini"}})

	worker, err := world.coordinator().Delegate(t.Context(), gateway.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter/research", Task: "lis",
	})
	if err != nil {
		t.Fatalf("delegate as role through the hub: %v", err)
	}
	if got.Args["name"] != worker || got.Args["vendor"] != "cedar" || got.Args["model"] != "gum-mini" {
		t.Fatalf("hub received name/vendor/model = %q/%q/%q, want %q/cedar/gum-mini", got.Args["name"], got.Args["vendor"], got.Args["model"], worker)
	}
	if got.Args[paramAgent] != "scripter" {
		t.Fatalf("hub received agent %q, want scripter", got.Args[paramAgent])
	}
}
