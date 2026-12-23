//go:build !windows

package host

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
)

type chatVerbs struct {
	posts atomic.Int32
	reads atomic.Int32
}

func newPluginWritesRig(t *testing.T, policy pluginWrites) (connRig, *chatVerbs) {
	t.Helper()
	rig := newConnRigClassed(t, connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked}, policy, map[string]bool{"chat": true})
	verbs := &chatVerbs{}
	post := contracts.Leaf(mustName(t, "post"), contracts.EffectSend, func(context.Context, contracts.Input) (contracts.Result, error) {
		verbs.posts.Add(1)
		return contracts.DataResult("posted"), nil
	}).Access(contracts.ResourceConnection).Param("text", "chat.text", false).Help(clitext.CmdHelpHealthDeep)
	read := contracts.Leaf(mustName(t, "read"), contracts.EffectRead, func(context.Context, contracts.Input) (contracts.Result, error) {
		verbs.reads.Add(1)
		return contracts.DataResult("read"), nil
	}).Access(contracts.ResourceConnection).Help(clitext.CmdHelpHealthDeep)
	wipe := contracts.Leaf(mustName(t, "wipe"), contracts.EffectAdmin, func(context.Context, contracts.Input) (contracts.Result, error) {
		verbs.posts.Add(1)
		return contracts.DataResult("wiped"), nil
	}).Access(contracts.ResourceConnection).Help(clitext.CmdHelpHealthDeep)
	chat := contracts.Family(mustName(t, "chat"), contracts.RoleOperator, contracts.Group(mustName(t, "channel"), post, read, wipe))
	if err := rig.hub.reg.Mount(contracts.PluginRoot(), chat); err != nil {
		t.Fatal(err)
	}
	return rig, verbs
}

func TestUnderAllowAPluginWriteRunsWithoutAQuestion(t *testing.T) {
	rig, verbs := newPluginWritesRig(t, pluginWritesAllow)
	if out, err := rig.dispatch(t, "chat", "channel", "post", "--text", "hi"); err != nil || out != "posted" {
		t.Fatalf("post = %q, %v", out, err)
	}
	if pending := pendingApprovals(rig.approvals, nil); len(pending) != 0 || verbs.posts.Load() != 1 {
		t.Fatalf("pending %+v, posts %d, want the post run at once", pending, verbs.posts.Load())
	}
}

func TestUnderAskAPluginWriteIsPutToTheOperatorAndAReadIsNot(t *testing.T) {
	rig, verbs := newPluginWritesRig(t, pluginWritesAsk)
	if out, err := rig.dispatch(t, "chat", "channel", "read"); err != nil || out != "read" {
		t.Fatalf("a declared read under ask = %q, %v, want it run at once", out, err)
	}
	for _, steward := range []bool{false, true} {
		if steward {
			if _, err := rig.store.SetRole("session:s1", "steward", ""); err != nil {
				t.Fatal(err)
			}
		}
		done := rig.dispatchAsync(t, []string{"chat", "channel", "post", "--text", "hi"})
		pending := onlyPending(t, rig.approvals)
		if pending.Tool != approval.VerbTool || pending.Subject != "chat channel post --text hi" {
			t.Fatalf("steward %v: pending = %+v, want the post asked", steward, pending)
		}
		answerApproval(rig.approvals, pending.ID, approval.Deny)
		if err := <-done; err == nil {
			t.Fatalf("steward %v: a refused post ran", steward)
		}
	}
	if verbs.posts.Load() != 0 {
		t.Fatalf("posts = %d, want none after the refusals", verbs.posts.Load())
	}
}

func TestAnUndeclaredPluginVerbIsRefusedToEveryRoleButTheOwner(t *testing.T) {
	rig, verbs := newPluginWritesRig(t, pluginWritesAllow)
	comment, commentErr := contracts.New("chat", "channel", "pin").Do(func(context.Context, contracts.Input) (contracts.Result, error) {
		verbs.posts.Add(1)
		return contracts.DataResult("commented"), nil
	})
	if commentErr != nil {
		t.Fatal(commentErr)
	}
	if err := registerVerbs(rig.hub.reg, comment); err != nil {
		t.Fatal(err)
	}
	if err := rig.store.AddPerson(state.Person{ID: "alex", Identities: []string{"chat:1"}}); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"member", "viewer", "operator"} {
		t.Run(role, func(t *testing.T) {
			err := authorizeUndeclaredPin(t, rig, "chat:1", role)
			if err == nil || !strings.Contains(err.Error(), undeclaredPinReason) {
				t.Fatalf("undeclared verb error = %v, want the reason it is refused", err)
			}
		})
	}
	t.Run("owner", func(t *testing.T) {
		if err := authorizeUndeclaredPin(t, rig, "chat:1", "owner"); err != nil {
			t.Fatalf("owner was refused the undeclared verb: %v", err)
		}
	})
	if _, err := rig.store.SetRole("session:s1", "steward", ""); err != nil {
		t.Fatal(err)
	}
	err := <-rig.dispatchAsync(t, []string{"chat", "channel", "pin", "--text", "hi"})
	if err == nil || !strings.Contains(err.Error(), undeclaredPinReason) {
		t.Fatalf("a steward session ran the undeclared verb: err = %v", err)
	}
	if verbs.posts.Load() != 0 {
		t.Fatalf("posts = %d, want the undeclared verb never run", verbs.posts.Load())
	}
}

const undeclaredPinReason = "this verb declares no resource or level, so only the owner runs it: a plugin verb"

func authorizeUndeclaredPin(t *testing.T, rig connRig, principal, role string) error {
	t.Helper()
	if _, err := rig.store.SetRole(principal, role, ""); err != nil {
		t.Fatal(err)
	}
	ctx := contracts.WithPrincipal(context.Background(), principal)
	_, err := rig.hub.authorize(ctx, []string{"chat", "channel", "pin", "--text", "hi"})
	return err
}

func newMountedPluginWritesRig(t *testing.T, policy pluginWrites) (connRig, *chatVerbs) {
	t.Helper()
	return newDeclaredPluginWritesRig(t, policy, func(post contracts.LeafNode) contracts.LeafNode { return post })
}

func newDeclaredPluginWritesRig(t *testing.T, policy pluginWrites, declare func(contracts.LeafNode) contracts.LeafNode) (connRig, *chatVerbs) {
	t.Helper()
	rig := newConnRigClassed(t, connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked}, policy, map[string]bool{"chat": true})
	verbs := &chatVerbs{}
	post := declare(contracts.Leaf(mustName(t, "post"), contracts.EffectWrite, func(context.Context, contracts.Input) (contracts.Result, error) {
		verbs.posts.Add(1)
		return contracts.DataResult("posted"), nil
	}).Access(contracts.ResourceConnection))
	gateway := declaredVerbsGateway{kind: "chat", cmds: []contracts.Command{contracts.Group(mustName(t, "channel"), post)}}
	families, err := CollectCommands([]contracts.GatewaySet{{Gateway: gateway}})
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	for index := range families {
		if err := rig.hub.reg.Mount(contracts.PluginRoot(), families[index].Node); err != nil {
			t.Fatalf("mount: %v", err)
		}
	}
	return rig, verbs
}

func TestAPluginWriteDeclaredNeverForSessionsIsRefusedWithoutAQuestion(t *testing.T) {
	for _, policy := range []pluginWrites{pluginWritesAsk, pluginWritesAllow} {
		for _, steward := range []bool{false, true} {
			t.Run(adminHolderCase(policy, steward), func(t *testing.T) {
				assertNeverForSessionsPluginWriteRefused(t, policy, steward)
			})
		}
	}
}

func assertNeverForSessionsPluginWriteRefused(t *testing.T, policy pluginWrites, steward bool) {
	t.Helper()
	rig, verbs := newDeclaredPluginWritesRig(t, policy, func(post contracts.LeafNode) contracts.LeafNode {
		return post.Sessions(contracts.SessionNever).Stewards(contracts.SessionNever)
	})
	if steward {
		if _, err := rig.store.SetRole("session:s1", "steward", ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := rig.refusalWithoutAQuestion(t, "chat", "channel", "post"); err == nil {
		t.Fatal("a session ran a plugin write declared never for sessions")
	}
	if verbs.posts.Load() != 0 {
		t.Fatalf("runs = %d, want the plugin write never run", verbs.posts.Load())
	}
}

func TestAMountedPluginWriteIsPutToTheOperatorUnderAskAndRunsUnderAllow(t *testing.T) {
	t.Run("ask", func(t *testing.T) {
		rig, verbs := newMountedPluginWritesRig(t, pluginWritesAsk)
		done := rig.dispatchAsync(t, []string{"chat", "channel", "post"})
		pending := onlyPending(t, rig.approvals)
		if pending.Tool != approval.VerbTool || pending.Subject != "chat channel post" {
			t.Fatalf("pending = %+v, want the mounted plugin write asked to the operator", pending)
		}
		answerApproval(rig.approvals, pending.ID, approval.Deny)
		if err := <-done; err == nil {
			t.Fatal("a refused mounted plugin write ran")
		}
		if verbs.posts.Load() != 0 {
			t.Fatalf("posts = %d, want none after the refusal", verbs.posts.Load())
		}
	})
	t.Run("allow", func(t *testing.T) {
		rig, verbs := newMountedPluginWritesRig(t, pluginWritesAllow)
		if out, err := rig.dispatch(t, "chat", "channel", "post"); err != nil || out != "posted" {
			t.Fatalf("post = %q, %v, want it run at once", out, err)
		}
		if pending := pendingApprovals(rig.approvals, nil); len(pending) != 0 || verbs.posts.Load() != 1 {
			t.Fatalf("pending %+v, posts %d, want the mounted write run without a question", pending, verbs.posts.Load())
		}
	})
}

func TestUnderAskARuleLetsThePluginWriteThrough(t *testing.T) {
	rig, verbs := newPluginWritesRig(t, pluginWritesAsk)
	if err := rig.store.AddApprovalRule("allow Herrscher(chat channel post *)"); err != nil {
		t.Fatal(err)
	}
	if out, err := rig.dispatch(t, "chat", "channel", "post", "--text", "hi"); err != nil || out != "posted" {
		t.Fatalf("post under a rule = %q, %v", out, err)
	}
	if pending := pendingApprovals(rig.approvals, nil); len(pending) != 0 || verbs.posts.Load() != 1 {
		t.Fatalf("pending %+v, posts %d, want the rule to let it through unasked", pending, verbs.posts.Load())
	}
}

func TestAPluginAdminVerbIsNeverPutToTheOperatorForASession(t *testing.T) {
	for _, policy := range []pluginWrites{pluginWritesAsk, pluginWritesAllow} {
		for _, steward := range []bool{false, true} {
			t.Run(adminHolderCase(policy, steward), func(t *testing.T) {
				assertAdminPluginVerbRefused(t, policy, steward)
			})
		}
	}
}

func adminHolderCase(policy pluginWrites, steward bool) string {
	holder := "agent"
	if steward {
		holder = "steward"
	}
	return policy.String() + " " + holder
}

func assertAdminPluginVerbRefused(t *testing.T, policy pluginWrites, steward bool) {
	t.Helper()
	rig, verbs := newPluginWritesRig(t, policy)
	if steward {
		if _, err := rig.store.SetRole("session:s1", "steward", ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := <-rig.dispatchAsync(t, []string{"chat", "channel", "wipe"}); err == nil {
		t.Fatal("a session ran a plugin verb declared admin")
	}
	if pending := pendingApprovals(rig.approvals, nil); len(pending) != 0 {
		t.Fatalf("pending %+v, want no question put to the operator for an admin plugin verb", pending)
	}
	if verbs.posts.Load() != 0 {
		t.Fatalf("runs = %d, want the admin plugin verb never run", verbs.posts.Load())
	}
}

func TestTheDaemonReadsAPluginWritesTypoAsAskAndWarnsOnce(t *testing.T) {
	cases := []struct {
		name, env, configured string
		want                  pluginWrites
		warning               string
	}{
		{"nothing set", "", "", pluginWritesAllow, ""},
		{"config ask", "", "ask", pluginWritesAsk, ""},
		{"env wins over config", "allow", "ask", pluginWritesAllow, ""},
		{"env letter case", " ASK ", "", pluginWritesAsk, ""},
		{"config typo", "", "alow", pluginWritesAsk, config.PluginWritesKey + ` is "alow"`},
		{"env wins over a config typo", "allow", "alow", pluginWritesAllow, config.PluginWritesKey + ` is "alow"`},
		{"env typo", "maybe", "allow", pluginWritesAsk, EnvPluginWrites + ` is "maybe"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(EnvPluginWrites, tc.env)
			settings, warnings := startSettingsWithPluginWrites(t, tc.configured)
			if settings.pluginWrites.policy != tc.want {
				t.Fatalf("policy = %v, want %v", settings.pluginWrites.policy, tc.want)
			}
			warned := strings.Count(warnings, "allow and ask")
			if tc.warning == "" && warned != 0 {
				t.Fatalf("a valid setting warned: %q", warnings)
			}
			if tc.warning != "" && (warned != 1 || !strings.Contains(warnings, tc.warning)) {
				t.Fatalf("warnings = %q, want one naming %q", warnings, tc.warning)
			}
		})
	}
}

func startSettingsWithPluginWrites(t *testing.T, configured string) (hubSettings, string) {
	t.Helper()
	encoded, err := json.Marshal(map[string]any{"approvals": map[string]string{"pluginWrites": configured}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if writeErr := os.WriteFile(path, encoded, 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}
	var warnings bytes.Buffer
	options := Options{ConfigPath: path, Warnings: &warnings, Language: i18n.English}
	settings, err := hubSettingsBeforeState(t.Context(), newHostMessages(), options, tailscale.Client{})
	if err != nil {
		t.Fatalf("start settings with %q in config.json: %v", configured, err)
	}
	return settings, warnings.String()
}

func TestHealthShowsThePluginWritesTypoAndTheAskInForce(t *testing.T) {
	configured := config.Config{Approvals: &config.ApprovalsConfig{PluginWrites: "alow"}}
	facts := measuredSelfTools(cli.NewRegistry(clitext.NewMessages()), configured, func(string) string { return "" }, newSelfToolsDrift(presentAsS1()))()
	if facts.PluginWrites != pluginWritesAskName || facts.PluginWritesUnknown != "alow" || facts.PluginWritesFrom != config.PluginWritesKey {
		t.Fatalf("self tools facts = %+v, want ask in force for alow in %s", facts, config.PluginWritesKey)
	}
}
