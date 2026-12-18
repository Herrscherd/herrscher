package host

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func memoryReads() [][]string {
	return [][]string{
		{memoryFamily, "search", "--text", "decision"},
		{memoryFamily, "locate", "--key", "facts/a"},
	}
}

func memoryMemberWrites() [][]string {
	return [][]string{
		{memoryFamily, "record", "--key", "facts/a", "--kind", "decision"},
		{memoryFamily, "unlink", "--from", "facts/a", "--to", "facts/b"},
	}
}

func memoryForget() []string {
	return []string{memoryFamily, "forget", "--key", "facts/a"}
}

func TestAViewerReadsTheMountedMemoryAndWritesNothing(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "viewer", "chat:2": "member"}), reg)
	for _, args := range memoryReads() {
		for _, principal := range []string{"chat:1", "chat:2"} {
			if _, err := h.authorize(contracts.WithPrincipal(context.Background(), principal), args); err != nil {
				t.Fatalf("%s was refused %v through the hub: %v", principal, args[:2], err)
			}
		}
		if routing := commandRouteOf(reg.Index(), mountedLeaf(t, reg, args[:2])); routing.writes || routing.daemon != contracts.DaemonNone {
			t.Fatalf("%v routed as %+v, want a read run where it is called", args[:2], routing)
		}
	}
	for _, args := range append(memoryMemberWrites(), memoryForget()) {
		kind, typed := hubRefusal(contracts.WithPrincipal(context.Background(), "chat:1"), h, args)
		if !typed || kind != authz.RefusalNeedsRole {
			t.Fatalf("a viewer running %v: refusal = %v, want needs-role", args[:2], kind)
		}
	}
}

func TestAMemberRecordsAndUnlinksButOnlyAnOperatorForgets(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "member", "chat:2": "operator"}), reg)
	member := contracts.WithPrincipal(context.Background(), "chat:1")
	for _, args := range memoryMemberWrites() {
		if _, err := h.authorize(member, args); err != nil {
			t.Fatalf("a member was refused %v through the hub: %v", args[:2], err)
		}
		if routing := commandRouteOf(reg.Index(), mountedLeaf(t, reg, args[:2])); !routing.writes || routing.daemon != contracts.DaemonNone {
			t.Fatalf("%v routed as %+v, want a write run where it is called", args[:2], routing)
		}
	}
	if kind, typed := hubRefusal(member, h, memoryForget()); !typed || kind != authz.RefusalNeedsRole {
		t.Fatalf("a member forgetting a memory node: refusal = %v, want needs-role", kind)
	}
	if _, err := h.authorize(contracts.WithPrincipal(context.Background(), "chat:2"), memoryForget()); err != nil {
		t.Fatalf("an operator was refused memory forget through the hub: %v", err)
	}
}

func TestASessionReadsAndRecordsItsMemoryButPutsAForgetToTheOperator(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, reg)
	for _, args := range append(memoryReads(), memoryMemberWrites()...) {
		for _, session := range []string{"revue", "lead"} {
			if _, err := h.authorize(withSessionPrincipal(context.Background(), session), args); err != nil {
				t.Fatalf("session %q was refused %v through the hub: %v", session, args[:2], err)
			}
		}
	}
	if kind, typed := hubRefusal(withSessionPrincipal(context.Background(), "revue"), h, memoryForget()); !typed || kind != authz.RefusalSessionAlone {
		t.Fatalf("a session forgetting a memory node: refusal = %v, want session-alone", kind)
	}
	forget := authz.RequestOf(reg.Index().Verb(memoryForget()[:2]))
	forget.Principal = authz.SessionPrincipal("revue")
	if !authz.Escalable(forget, authz.Agent()) {
		t.Fatal("a session's memory forget is not put to the operator")
	}
	if _, err := h.authorize(withSessionPrincipal(context.Background(), "lead"), memoryForget()); err != nil {
		t.Fatalf("a steward was refused memory forget through the hub: %v", err)
	}
}

func TestAPluginMemoryVerbUnderTheMountedMemoryFamilyKeepsItsDecision(t *testing.T) {
	var warnings bytes.Buffer
	restorePath := []string{memoryFamily, "restore"}
	restore := neutralMemoryVerbAt(restorePath, &contracts.Access{Resource: contracts.ResourceFolder, Level: contracts.LevelWrite})
	probePath := []string{memoryFamily, "probe"}
	probe := neutralMemoryVerbAt(probePath, &contracts.Access{Resource: contracts.ResourceFolder, Level: contracts.LevelWrite})
	closed := []string{uiFamily, "probe"}
	reg, err := buildRegistryWithPluginMemoryVerbs(t, i18n.English, &warnings, restore, probe, neutralMemoryVerbAt(closed, adminAccess()))
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	if path, _, taken := reg.Index().Resolve(restorePath); !taken || !slices.Equal(path, restorePath) || !reg.Contributed(path) {
		t.Fatalf("the plugin memory restore is not the verb that runs: path %v, taken %v", path, taken)
	}
	if !strings.Contains(warnings.String(), "ui probe") || !strings.Contains(warnings.String(), "only admits the families memory, skill") {
		t.Fatalf("the notice does not name the open families read on the tree: %q", warnings.String())
	}
	st := authzState(t, []state.Session{{Name: "revue"}}, map[string]string{"chat:1": "viewer", "chat:2": "member"})
	h := authzHubOver(t, st, reg)
	for _, ctx := range []context.Context{contracts.WithPrincipal(context.Background(), "chat:2"), withSessionPrincipal(context.Background(), "revue")} {
		if _, err := h.authorize(ctx, restorePath); err != nil {
			t.Fatalf("the plugin memory restore was refused through the hub: %v", err)
		}
	}
	if kind, typed := hubRefusal(contracts.WithPrincipal(context.Background(), "chat:1"), h, restorePath); !typed || kind != authz.RefusalNeedsRole {
		t.Fatalf("a viewer running the plugin memory restore: refusal = %v, want needs-role", kind)
	}
	if kind, typed := hubRefusal(contracts.WithPrincipal(context.Background(), "chat:2"), h, probePath); !typed || kind != authz.RefusalNeedsRole {
		t.Fatalf("a member running another plugin memory verb: refusal = %v, want needs-role", kind)
	}
	if _, err := h.authorize(withSessionPrincipal(context.Background(), "revue"), probePath); err != nil {
		t.Fatalf("the session was refused another plugin memory verb through the hub: %v", err)
	}
}

func TestAMemoryFamilyIsOpenToPluginsOnlyOnceItIsMounted(t *testing.T) {
	probe := neutralMemoryVerbAt([]string{memoryFamily, "probe"}, adminAccess())
	err := addPluginMemoryVerbs(cli.NewRegistry(clitext.NewMessages()), newHostMessages(), []contracts.MemoryVerb{probe})
	if refused, closed := errors.AsType[*pluginMemoryFamilyError](err); !closed || refused.Families != "" {
		t.Fatalf("a memory verb before the family is mounted: err = %v, want it set aside with no open family", err)
	}
	if err := addPluginMemoryVerbs(memoryFamilyRegistry(t), newHostMessages(), []contracts.MemoryVerb{probe}); err != nil {
		t.Fatalf("a memory verb under the mounted family was set aside: %v", err)
	}
}
