package worktreecmd_test

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/internal/worktree/worktreecmd"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

type fakeRules struct {
	rules worktreerules.Rules
}

func (f *fakeRules) Rules(_ context.Context, _ string) (worktreerules.Rules, error) {
	return f.rules, nil
}

func (f *fakeRules) SetWorktreeRules(_ context.Context, _ string, update worktreerules.Update) (worktreerules.Rules, error) {
	rules, err := f.rules.Updated(update)
	if err != nil {
		return worktreerules.Rules{}, err
	}
	f.rules = rules
	return rules, nil
}

func registryWithRules(t *testing.T, workspaces worktree.Workspaces, rules worktreecmd.ProjectRules) *cli.Registry {
	t.Helper()
	return registryWithHosts(t, workspaces, rules, noHosts{})
}

func registryWithHosts(t *testing.T, workspaces worktree.Workspaces, rules worktreecmd.ProjectRules, remotes worktree.Remotes) *cli.Registry {
	t.Helper()
	messages := clitext.NewMessages()
	inventory := worktree.NewInventory(worktree.InventoryNeeds{
		Workspaces: workspaces,
		Checkouts:  worktree.NewWorktreer(messages, fixtureInstance),
		Log:        slog.New(slog.DiscardHandler),
	})
	node, err := worktreecmd.Family(inventory, remotes, rules, messages, func() i18n.Language { return i18n.English })
	if err != nil {
		t.Fatal(err)
	}
	registry := cli.NewRegistry(messages)
	if err := registry.MountNative(node); err != nil {
		t.Fatal(err)
	}
	return registry
}

func entriesOf(t *testing.T, view map[string]any) map[string]map[string]any {
	t.Helper()
	list, ok := view["rules"].([]any)
	if !ok {
		t.Fatalf("no rules list in %v", view)
	}
	entries := make(map[string]map[string]any)
	for _, item := range list {
		entry, ok := item.(map[string]any)
		name, named := entry["rule"].(string)
		if !ok || !named {
			t.Fatalf("malformed rule entry %v", item)
		}
		entries[name] = entry
	}
	return entries
}

func TestRulesAnswersEveryRuleWithItsDefault(t *testing.T) {
	registry := registryWithRules(t, newSingleRepository(t), &fakeRules{})
	entries := entriesOf(t, answer(t, registry, "rules --project=work"))
	requireAnswer(t, entries["base"], `{"rule":"base","value":"origin","default":true}`)
	requireAnswer(t, entries["template"], `{"rule":"template","value":"{type}/{issue}-{titre}","default":true}`)
	requireAnswer(t, entries["after-merge"], `{"rule":"after-merge","value":"keep","default":true}`)
	requireAnswer(t, entries["push"], `{"rule":"push","value":"manual","default":true}`)
	requireAnswer(t, entries["forbidden"], `{"rule":"forbidden","value":["master","release/*"],"default":true}`)
}

func TestSetRulesChangesOnlyTheRuleItNamesAndAnswersTheRules(t *testing.T) {
	registry := registryWithRules(t, newSingleRepository(t), &fakeRules{})
	view := answer(t, registry, "set-rules --project=work --base=head")
	entries := entriesOf(t, view)
	requireAnswer(t, entries["base"], `{"rule":"base","value":"head","default":false}`)
	requireAnswer(t, entries["push"], `{"rule":"push","value":"manual","default":true}`)
	requireAnswer(t, view["project"], `"work"`)
}

func TestSetRulesRefusesAWholeUpdateWhenOneValueIsInvalid(t *testing.T) {
	registry := registryWithRules(t, newSingleRepository(t), &fakeRules{})
	if out, err := run(t, registry, "set-rules --project=work --base=head --push=sometimes"); err == nil || !strings.Contains(err.Error(), "sometimes") {
		t.Fatalf("set-rules answered %q, %v, want a refusal naming the value", out, err)
	}
	entries := entriesOf(t, answer(t, registry, "rules --project=work"))
	requireAnswer(t, entries["base"], `{"rule":"base","value":"origin","default":true}`)
}

func TestSetRulesRefusesATemplateThatIsNoBranchName(t *testing.T) {
	registry := registryWithRules(t, newSingleRepository(t), &fakeRules{})
	if _, err := run(t, registry, "set-rules --project=work --template={type}/{issue}..{titre}"); err == nil {
		t.Fatal("set-rules accepted a template that is no branch name")
	}
}

func TestAttachRefusesABranchTheRulesForbid(t *testing.T) {
	workspace := newSingleRepository(t)
	gitenvtest.Git(t, workspace.repo(), "branch", "release/1.0")
	registry := registryWithRules(t, workspace, &fakeRules{})
	if out, err := run(t, registry, "attach --project=work --branch=release/1.0"); err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Fatalf("attach answered %q, %v, want the branch refused as forbidden", out, err)
	}
}

func TestAttachAllowsABranchOnceTheProjectNoLongerForbidsIt(t *testing.T) {
	workspace := newSingleRepository(t)
	gitenvtest.Git(t, workspace.repo(), "branch", "release/1.0")
	registry := registryWithRules(t, workspace, &fakeRules{})
	answer(t, registry, "set-rules --project=work --forbidden=main")
	requireAnswer(t, answer(t, registry, "attach --project=work --branch=release/1.0"), `{"branch":"release/1.0","path":"`+workspace.sessionPath("release-1.0")+`"}`)
}
