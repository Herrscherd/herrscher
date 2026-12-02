//go:build !windows

package host

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/approval"
)

type chatVerbs struct {
	posts atomic.Int32
	reads atomic.Int32
}

func newPluginWritesRig(t *testing.T, policy pluginWrites) (driveRig, *chatVerbs) {
	t.Helper()
	rig := newDriveRig(t, connectors.Instance{Name: "gdrive", Kind: connectorstest.KindLinked})
	verbs := &chatVerbs{}
	post := contracts.New("chat", "channel", "post").Param("text", "chat.text", false).Do(func(context.Context, contracts.Input) (contracts.Result, error) {
		verbs.posts.Add(1)
		return contracts.DataResult("posted"), nil
	})
	read := contracts.New("chat", "channel", "read").Reads().Do(func(context.Context, contracts.Input) (contracts.Result, error) {
		verbs.reads.Add(1)
		return contracts.DataResult("read"), nil
	})
	if err := addVerbs(rig.hub.reg, post, read); err != nil {
		t.Fatal(err)
	}
	rig.hub.contributedKinds = map[string]bool{"chat": true}
	rig.hub.pluginWrites = policy
	return rig, verbs
}

func TestUnderAllowAPluginWriteRunsWithoutAQuestion(t *testing.T) {
	rig, verbs := newPluginWritesRig(t, pluginWritesAllow)
	if out, err := rig.dispatch(t, "chat", "channel", "post", "--text", "hi"); err != nil || out != "posted" {
		t.Fatalf("post = %q, %v", out, err)
	}
	if pending := pendingApprovals(rig.approvals); len(pending) != 0 || verbs.posts.Load() != 1 {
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

func TestUnderAskARuleLetsThePluginWriteThrough(t *testing.T) {
	rig, verbs := newPluginWritesRig(t, pluginWritesAsk)
	if err := rig.store.AddApprovalRule("allow Herrscher(chat channel post *)"); err != nil {
		t.Fatal(err)
	}
	if out, err := rig.dispatch(t, "chat", "channel", "post", "--text", "hi"); err != nil || out != "posted" {
		t.Fatalf("post under a rule = %q, %v", out, err)
	}
	if pending := pendingApprovals(rig.approvals); len(pending) != 0 || verbs.posts.Load() != 1 {
		t.Fatalf("pending %+v, posts %d, want the rule to let it through unasked", pending, verbs.posts.Load())
	}
}

func TestThePluginWritesSettingFailsClosed(t *testing.T) {
	env := func(value string) func(string) string {
		return func(name string) string {
			if name == EnvPluginWrites {
				return value
			}
			return ""
		}
	}
	configured := config.Config{Approvals: &config.ApprovalsConfig{PluginWrites: "ask"}}
	cases := []struct {
		env     string
		config  config.Config
		want    pluginWrites
		unknown string
	}{
		{"", config.Config{}, pluginWritesAllow, ""},
		{"", configured, pluginWritesAsk, ""},
		{"allow", configured, pluginWritesAllow, ""},
		{" ASK ", config.Config{}, pluginWritesAsk, ""},
		{"maybe", config.Config{}, pluginWritesAsk, "maybe"},
		{"", config.Config{Approvals: &config.ApprovalsConfig{PluginWrites: "never"}}, pluginWritesAsk, "never"},
	}
	for _, tc := range cases {
		got := resolvePluginWrites(env(tc.env), tc.config)
		if got.policy != tc.want || got.unknown != tc.unknown {
			t.Errorf("env %q, config %q: %+v, want %v and unknown %q", tc.env, tc.config.PluginWrites(), got, tc.want, tc.unknown)
		}
	}
	if !strings.Contains(newHostMessages().text(i18n.English, "warn.plugin_writes_unknown", map[string]any{valueParam: "maybe"}), "maybe") {
		t.Fatal("the warning does not name the value it refused")
	}
}
