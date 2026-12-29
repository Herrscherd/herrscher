package host

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/schedule/schedulecmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func scheduleList() []string { return []string{schedulecmd.FamilyName, "list"} }

func scheduleAddNamed(name, session string) []string {
	return []string{schedulecmd.FamilyName, "add", "--name", name, "--session", session, "--every", "1h", "--task", "revue"}
}

func scheduleAddFor(session string) []string { return scheduleAddNamed("digest", session) }

func scheduleWrites() [][]string {
	return [][]string{
		scheduleAddFor("revue"),
		{schedulecmd.FamilyName, "rm", "--name", "digest"},
		{schedulecmd.FamilyName, "pause", "--name", "digest"},
		{schedulecmd.FamilyName, "resume", "--name", "digest"},
		{schedulecmd.FamilyName, "run", "--name", "digest"},
	}
}

func scheduleRolesHub(t *testing.T) (*hub, *cli.Registry) {
	t.Helper()
	reg := productionRegistry(t)
	return authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "owner", "chat:2": "operator", "chat:3": "member", "chat:4": "viewer"}), reg), reg
}

func TestEveryRoleListsTheMountedSchedulesWhereItIsCalled(t *testing.T) {
	h, reg := scheduleRolesHub(t)
	for _, principal := range []string{"chat:1", "chat:2", "chat:3", "chat:4"} {
		if _, err := h.door.authorize(contracts.WithPrincipal(context.Background(), principal), scheduleList()); err != nil {
			t.Fatalf("%s was refused schedule list through the hub: %v", principal, err)
		}
	}
	if routing := mountedRoute(t, reg, scheduleList()); routing.writes || routing.daemon != command.DaemonNone || routing.stateLocked {
		t.Fatalf("schedule list routed as %+v, want an unlocked read run where it is called", routing)
	}
}

func TestOnlyAnOperatorChangesSchedulesThroughTheMountedLeaves(t *testing.T) {
	h, reg := scheduleRolesHub(t)
	for _, args := range scheduleWrites() {
		for _, principal := range []string{"chat:1", "chat:2"} {
			if _, err := h.door.authorize(contracts.WithPrincipal(context.Background(), principal), args); err != nil {
				t.Fatalf("%s was refused %v through the hub: %v", principal, args[:2], err)
			}
		}
		for _, principal := range []string{"chat:3", "chat:4"} {
			if kind, typed := hubRefusal(contracts.WithPrincipal(context.Background(), principal), h, args); !typed || kind != authz.RefusalNeedsRole {
				t.Fatalf("%s running %v: refusal = %v, want needs-role", principal, args[:2], kind)
			}
		}
		if routing := mountedRoute(t, reg, args[:2]); !routing.writes || routing.daemon != command.DaemonNone || routing.stateLocked {
			t.Fatalf("%v routed as %+v, want an unlocked write run where it is called", args[:2], routing)
		}
	}
}

func scheduleSessionsHub(t *testing.T) *hub {
	t.Helper()
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	return authzHubOver(t, st, productionRegistry(t))
}

func TestASessionListsSchedulesAndPutsAChangeToTheOperatorWhileAStewardMakesIt(t *testing.T) {
	h := scheduleSessionsHub(t)
	for _, session := range []string{"revue", "lead"} {
		if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session)), scheduleList()); err != nil {
			t.Fatalf("session %q was refused schedule list through the hub: %v", session, err)
		}
	}
	for _, args := range scheduleWrites() {
		if kind, typed := hubRefusal(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), h, args); !typed || kind != authz.RefusalSessionAlone {
			t.Fatalf("a session running %v: refusal = %v, want session-alone", args[:2], kind)
		}
		request := authz.RequestOf(h.reg.Index().Verb(args[:2]))
		request.Principal = authz.SessionPrincipal("revue")
		if !authz.Escalable(request, authz.Agent()) {
			t.Fatalf("a session's %v is not put to the operator", args[:2])
		}
	}
	for _, args := range append(scheduleWrites()[1:], scheduleAddFor("lead")) {
		admitted, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead")), args)
		if err != nil {
			t.Fatalf("a steward was refused %v through the hub: %v", args[:2], err)
		}
		if admitted.Session != "lead" {
			t.Fatalf("the steward's %v was admitted as %+v, want a run announced to the steward", args[:2], admitted)
		}
	}
}

func TestOnlyTheSessionParameterOfScheduleAddNamesASession(t *testing.T) {
	h := scheduleSessionsHub(t)
	steward := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead"))
	if kind, typed := hubRefusal(steward, h, scheduleAddFor("revue")); !typed || kind != authz.RefusalOtherSession {
		t.Fatalf("a steward scheduling a turn for another session: refusal = %v, want other-session", kind)
	}
	if kind, typed := hubRefusal(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), h, scheduleAddFor("lead")); !typed || kind != authz.RefusalSessionAlone {
		t.Fatalf("a session scheduling a turn for another session: refusal = %v, want session-alone", kind)
	}
	for _, args := range scheduleWrites()[1:] {
		named := []string{schedulecmd.FamilyName, args[1], "--name", "revue"}
		if _, err := h.door.authorize(steward, named); err != nil {
			t.Fatalf("the steward's %v on a schedule named like a session was refused: %v, a schedule name is not a session", args[:2], err)
		}
	}
}

func projectRolePhrase(t *testing.T, lang i18n.Language) string {
	t.Helper()
	phrase, err := clitext.Text(lang, clitext.HostFaultProjectRole, nil)
	if err != nil {
		t.Fatal(err)
	}
	return phrase
}

func TestTheErrorOfAMountedScheduleLeafSpeaksTheLanguageOfTheSessionItsParameterNames(t *testing.T) {
	st := governedMemoryState(t)
	nightlyBy(t, st)
	if _, err := st.SetSessionLanguage("lead", "fr"); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Name: "nightly", Person: "lea", Language: "fr"}, nil); err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountScheduleFamily(reg, clitext.NewMessages(), testLanguage(), st, fakeAgents{known: map[string]bool{"scout": true}}, serving{}.fireSchedule); err != nil {
		t.Fatalf("mountScheduleFamily: %v", err)
	}
	localizeCommandErrors(clitext.NewMessages(), reg, st, newOperatorLanguage(i18n.English))
	english, french := projectRolePhrase(t, i18n.English), projectRolePhrase(t, i18n.French)
	if english == french {
		t.Fatal("the french and english texts of a project role too low are identical, the test proves nothing")
	}
	reader := withPrincipal(authz.Principal{ID: "chat:2"})
	for _, verb := range []string{"rm", "pause", "resume", "run"} {
		_, err := reg.Dispatch(reader, []string{schedulecmd.FamilyName, verb, "--name", "nightly"})
		if err == nil || !strings.Contains(err.Error(), english) {
			t.Fatalf("schedule %s --name nightly gave %v, want the operator's english %q: a schedule name is not a session", verb, err, english)
		}
	}
	_, err := reg.Dispatch(reader, scheduleAddNamed("weekly", "lead"))
	if err == nil || !strings.Contains(err.Error(), french) {
		t.Fatalf("schedule add --session lead gave %v, want the french %q of the session it names", err, french)
	}
}
