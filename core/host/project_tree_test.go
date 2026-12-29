package host

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func projectReads() [][]string {
	return [][]string{{"project", "list"}, {"project", "show", "--name", "shop"}}
}

func projectMemberWrites() [][]string {
	return [][]string{
		{"project", "add", "--project", "shop", "--member", "ana", "--role", "write"},
		{"project", "remove", "--project", "shop", "--member", "ana"},
		{"project", "role", "--project", "shop", "--member", "ana", "--role", "read"},
		{"project", "host-add", "--project", "shop", "--host", "vps"},
		{"project", "visibility", "--project", "shop", "--visibility", "org"},
		{"project", "abbrev-set", "--project", "shop", "--abbrev", "SH"},
		{"project", "abbrev-clear", "--project", "shop"},
		{"project", "element", "--project", "shop", "--kind", "repo", "--ref", "api", "--visibility", "org"},
		{"project", "invite", "--project", "shop", "--role", "read"},
		{"project", "invite-revoke", "token"},
	}
}

func projectOperatorWrites() [][]string {
	return [][]string{
		{"project", "create", "--name", "shop"},
		{"project", "repo-add", "--project", "shop", "--repo", "api"},
		{"project", "repo-remove", "--project", "shop", "--repo", "api"},
	}
}

func projectJoin() []string {
	return []string{"project", "join", "token"}
}

func hubRefusal(ctx context.Context, h *hub, args []string) (authz.RefusalKind, bool) {
	_, err := h.door.authorize(ctx, args)
	refusal, typed := errors.AsType[*admission.DeniedError](err)
	if !typed {
		return authz.RefusalNone, false
	}
	return refusal.Refusal.Kind, true
}

func TestAViewerReadsTheMountedProjectsAndWritesNothing(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "viewer", "chat:2": "member"}), reg)
	for _, args := range projectReads() {
		for _, principal := range []string{"chat:1", "chat:2"} {
			if _, err := h.door.authorize(contracts.WithPrincipal(context.Background(), principal), args); err != nil {
				t.Fatalf("%s was refused %v through the hub: %v", principal, args[:2], err)
			}
		}
		if routing := mountedRoute(t, reg, args[:2]); routing.writes || routing.daemon != command.DaemonIfRunning {
			t.Fatalf("%v routed as %+v, want a read the running daemon decides", args[:2], routing)
		}
	}
	for _, args := range append(projectMemberWrites(), projectOperatorWrites()...) {
		kind, typed := hubRefusal(contracts.WithPrincipal(context.Background(), "chat:1"), h, args)
		if !typed || kind != authz.RefusalNeedsRole {
			t.Fatalf("a viewer running %v: refusal = %v, want needs-role", args[:2], kind)
		}
	}
}

func TestAViewerJoinsAProjectThroughTheMountedLeaf(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "viewer"}), reg)
	if _, err := h.door.authorize(contracts.WithPrincipal(context.Background(), "chat:1"), projectJoin()); err != nil {
		t.Fatalf("a viewer was refused project join through the hub: %v", err)
	}
	if routing := mountedRoute(t, reg, projectJoin()[:2]); !routing.writes || routing.daemon != command.DaemonIfRunning {
		t.Fatalf("project join routed as %+v, want a write the running daemon decides", routing)
	}
}

func TestAMemberChangesAProjectButOnlyAnOperatorCreatesOneOrMovesItsRepositories(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "member", "chat:2": "operator"}), reg)
	member := contracts.WithPrincipal(context.Background(), "chat:1")
	for _, args := range projectMemberWrites() {
		if _, err := h.door.authorize(member, args); err != nil {
			t.Fatalf("a member was refused %v through the hub: %v", args[:2], err)
		}
	}
	for _, args := range projectOperatorWrites() {
		kind, typed := hubRefusal(member, h, args)
		if !typed || kind != authz.RefusalNeedsRole {
			t.Fatalf("a member running %v: refusal = %v, want needs-role", args[:2], kind)
		}
		if _, err := h.door.authorize(contracts.WithPrincipal(context.Background(), "chat:2"), args); err != nil {
			t.Fatalf("an operator was refused %v through the hub: %v", args[:2], err)
		}
		if routing := mountedRoute(t, reg, args[:2]); !routing.writes || routing.daemon != command.DaemonIfRunning {
			t.Fatalf("%v routed as %+v, want a write the running daemon decides", args[:2], routing)
		}
	}
}

func TestASessionListsTheMountedProjectsAndNeverRunsAnotherProjectVerb(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, reg)
	list := []string{"project", "list"}
	if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), list); err != nil {
		t.Fatalf("a session was refused project list through the hub: %v", err)
	}
	if kind, typed := hubRefusal(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead")), h, list); !typed || kind != authz.RefusalNeverForSession {
		t.Fatalf("a steward listing the projects: refusal = %v, want never-for-session", kind)
	}
	others := append(append([][]string{projectReads()[1], projectJoin()}, projectMemberWrites()...), projectOperatorWrites()...)
	for _, args := range others {
		for _, session := range []string{"revue", "lead"} {
			if kind, typed := hubRefusal(authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session)), h, args); !typed || kind != authz.RefusalNeverForSession {
				t.Fatalf("session %q running %v: refusal = %v, want never-for-session", session, args[:2], kind)
			}
		}
	}
}
