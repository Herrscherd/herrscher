package host

import (
	"context"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet/fleetcmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func hostOperatorLeaves() [][]string {
	return [][]string{
		{fleetcmd.FamilyName, "add", "--name", "build1", "--ssh", "me@build1", "--workspace", "/srv/work"},
		{fleetcmd.FamilyName, "check", "--name", "build1"},
		{fleetcmd.FamilyName, "provision", "--name", "build1"},
		{fleetcmd.FamilyName, "trust", "--name", "build1"},
		{fleetcmd.FamilyName, "set", "--name", "build1", "--max-sessions", "2"},
		{fleetcmd.FamilyName, "rm", "--name", "build1"},
		{fleetcmd.FamilyName, "discover"},
	}
}

func hostListArgs() []string { return []string{fleetcmd.FamilyName, "list"} }

func hostChanges() []string { return []string{"add", "provision", "trust", "set", "rm"} }

func hostRolesHub(t *testing.T) *hub {
	t.Helper()
	st := authzState(t, []state.Session{{Name: "revue"}}, map[string]string{"chat:1": "owner", "chat:2": "operator", "chat:3": "member", "chat:4": "viewer"})
	return authzHubOver(t, st, productionRegistry(t))
}

func TestAnOperatorRunsEveryHostLeafWhileAMemberAndAViewerOnlyListTheHosts(t *testing.T) {
	h := hostRolesHub(t)
	for _, args := range hostOperatorLeaves() {
		checkLeafRoles(t, h, args, []string{"chat:1", "chat:2"}, []string{"chat:3", "chat:4"})
	}
	checkLeafRoles(t, h, hostListArgs(), []string{"chat:1", "chat:2", "chat:3", "chat:4"}, nil)
}

func TestEveryHostLeafRunsInTheDaemonWhenItListensAndOnlyItsChangesAreWrites(t *testing.T) {
	reg := productionRegistry(t)
	for _, args := range append(hostOperatorLeaves(), hostListArgs()) {
		want := leafRoute{daemon: contracts.DaemonIfRunning, writes: slices.Contains(hostChanges(), args[1])}
		if routing := mountedRoute(t, reg, args[:2]); routing != want {
			t.Fatalf("%v routed as %+v, want %+v", args[:2], routing, want)
		}
	}
}

func hostSessionsHub(t *testing.T) *hub {
	t.Helper()
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	return authzHubOver(t, st, productionRegistry(t))
}

func TestASessionListsTheHostsAndPutsEveryOtherHostLeafToTheOperator(t *testing.T) {
	h := hostSessionsHub(t)
	if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), hostListArgs()); err != nil {
		t.Fatalf("a session was refused host list: %v", err)
	}
	for _, args := range hostOperatorLeaves() {
		if kind, typed := hubRefusal(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), h, args); !typed || kind != authz.RefusalSessionAlone {
			t.Fatalf("a session running %v: refusal = %v, want session-alone", args[:2], kind)
		}
		request := authz.RequestOf(h.reg.Index().Verb(args[:2]))
		request.Principal = authz.SessionPrincipal("revue")
		if !authz.Escalable(request, authz.Agent()) {
			t.Fatalf("a session's %v is not put to the operator", args[:2])
		}
	}
}

func TestAStewardRunsEveryHostLeafAndOnlyItsChangesAreAnnounced(t *testing.T) {
	h := hostSessionsHub(t)
	for _, args := range append(hostOperatorLeaves(), hostListArgs()) {
		admitted, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead")), args)
		if err != nil {
			t.Fatalf("a steward was refused %v through the hub: %v", args[:2], err)
		}
		if announced := slices.Contains(hostChanges(), args[1]); (admitted.Session == "lead") != announced {
			t.Fatalf("the steward's %v was admitted as %+v, want announced=%v", args[:2], admitted, announced)
		}
	}
}

func hostRmErrorIn(t *testing.T, operator i18n.Language, sessions []state.Session) string {
	t.Helper()
	st := authzState(t, sessions, nil)
	reg := cli.NewRegistry(clitext.NewMessages())
	options := hostOptions(testRuntime(t), operator)
	if err := mountHosts(reg, clitext.NewMessages(), options, newHostDesk(clitext.NewMessages(), options, st)); err != nil {
		t.Fatalf("mountHosts: %v", err)
	}
	localizeCommandErrors(clitext.NewMessages(), reg, st, newOperatorLanguage(operator))
	_, err := reg.Dispatch(context.Background(), []string{fleetcmd.FamilyName, "rm", "--name", "build1"})
	if err == nil {
		t.Fatal("host rm of an unknown host succeeded")
	}
	return err.Error()
}

func TestTheErrorOfAHostLeafSpeaksTheOperatorLanguageAndNotThatOfASessionNamedLikeTheHost(t *testing.T) {
	english := hostRmErrorIn(t, i18n.English, nil)
	if english == hostRmErrorIn(t, i18n.French, nil) {
		t.Fatal("the french and english errors of host rm are identical, the test proves nothing")
	}
	if got := hostRmErrorIn(t, i18n.English, []state.Session{{Name: "build1", Language: "fr"}}); got != english {
		t.Fatalf("host rm --name build1 answered %q, want the operator's english %q and not the language of the session named build1", got, english)
	}
}
