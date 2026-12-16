package host

import (
	"context"
	"io"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declare"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type declaredVerbsGateway struct {
	contracts.Gateway

	kind string
	cmds []contracts.Cmd
}

func (f declaredVerbsGateway) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: f.kind, Category: contracts.CategoryGateway}
}

func (f declaredVerbsGateway) Commands() []contracts.Cmd {
	return f.cmds
}

func TestAnUndeclaredGatewayVerbIsRefusedOutsideTheOwner(t *testing.T) {
	handler := func(context.Context, contracts.Input) (contracts.Result, error) {
		return contracts.DataResult("ran"), nil
	}
	gateway := declaredVerbsGateway{kind: "alpha", cmds: []contracts.Cmd{
		declare.Cmd(contracts.New("channel", "read").Help("fake").Do(handler)),
		declare.Cmd(contracts.New("channel", "post").Help("fake").Access(contracts.ResourceFolder, contracts.LevelRead).Do(handler)),
	}}
	cmds, err := CollectCommands([]contracts.GatewaySet{{Gateway: gateway}})
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	for _, c := range cmds {
		if addErr := reg.Add(c); addErr != nil {
			t.Fatalf("add: %v", addErr)
		}
	}
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "agent"}}, map[string]string{"session:revue": "steward", "session:agent": "agent"})
	h := testHub(t, &hub{messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, live: make(map[string]liveSession), contributedKinds: contributedKinds(cmds)})
	for _, session := range []string{"revue", "agent"} {
		ctx := withSessionPrincipal(context.Background(), session)
		if _, err := h.authorize(ctx, []string{"alpha", "channel", "post"}); err != nil {
			t.Fatalf("%s was refused the declared gateway verb: %v", session, err)
		}
	}
	if _, err := h.authorize(withSessionPrincipal(context.Background(), "revue"), []string{"alpha", "channel", "read"}); err == nil {
		t.Fatal("a steward ran a gateway verb that declares no access")
	}
	if _, err := h.authorize(withSessionPrincipal(context.Background(), "agent"), []string{"alpha", "channel", "read"}); err == nil {
		t.Fatal("an agent ran a gateway verb that declares no access")
	}
}

type fakeContributor struct {
	kind  string
	paths [][]string
}

func (f fakeContributor) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: f.kind, Category: contracts.CategoryGateway}
}

func (f fakeContributor) Commands() []contracts.Cmd {
	out := make([]contracts.Cmd, 0, len(f.paths))
	for _, p := range f.paths {
		out = append(out, declare.Cmd(contracts.New(p...).Help("fake").Do(
			func(context.Context, contracts.Input) (contracts.Result, error) {
				return contracts.DataResult(f.kind), nil
			},
		)))
	}
	return out
}

func (f fakeContributor) Post(context.Context, contracts.Conversation, string) (contracts.MessageID, error) {
	return "", nil
}

func (f fakeContributor) Reply(context.Context, contracts.Conversation, contracts.MessageID, string) (contracts.MessageID, error) {
	return "", nil
}

func (f fakeContributor) React(context.Context, contracts.Conversation, contracts.MessageID, string) error {
	return nil
}

func (f fakeContributor) Menu(context.Context, contracts.Conversation, contracts.MessageID, string, []contracts.Choice) error {
	return nil
}

type mute struct{}

func (mute) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: "mute", Category: contracts.CategoryGateway}
}

func (mute) Post(context.Context, contracts.Conversation, string) (contracts.MessageID, error) {
	return "", nil
}

func (mute) Reply(context.Context, contracts.Conversation, contracts.MessageID, string) (contracts.MessageID, error) {
	return "", nil
}

func (mute) React(context.Context, contracts.Conversation, contracts.MessageID, string) error {
	return nil
}

func (mute) Menu(context.Context, contracts.Conversation, contracts.MessageID, string, []contracts.Choice) error {
	return nil
}

func TestSamePathFromTwoPluginsBothLand(t *testing.T) {
	cmds, err := CollectCommands([]contracts.GatewaySet{
		{Gateway: fakeContributor{kind: "alpha", paths: [][]string{{"channel", "read"}}}},
		{Gateway: fakeContributor{kind: "beta", paths: [][]string{{"channel", "read"}}}},
	})
	if err != nil {
		t.Fatalf("two distinct plugins must not collide: %v", err)
	}
	got := make(map[string]bool)
	for _, c := range cmds {
		got[strings.Join(c.Path, " ")] = true
	}
	if !got["alpha channel read"] || !got["beta channel read"] {
		t.Fatalf("both must land under their own kind, got %v", got)
	}
}

func TestSelfCollisionFailsByName(t *testing.T) {
	_, err := CollectCommands([]contracts.GatewaySet{
		{Gateway: fakeContributor{kind: "alpha", paths: [][]string{{"channel", "read"}, {"channel", "read"}}}},
	})
	if err == nil {
		t.Fatal("a duplicate path within one plugin must be refused")
	}
	if !strings.Contains(err.Error(), "alpha") || !strings.Contains(err.Error(), "channel read") {
		t.Fatalf("the error must name the plugin and the path: %v", err)
	}
}

func TestNonContributorIsLeftAlone(t *testing.T) {
	cmds, err := CollectCommands([]contracts.GatewaySet{{Gateway: mute{}}})
	if err != nil {
		t.Fatalf("a plain gateway must be no trouble: %v", err)
	}
	if len(cmds) != 0 {
		t.Fatalf("a plain gateway contributes nothing, got %d", len(cmds))
	}
}

func TestNilGatewayIsSkipped(t *testing.T) {
	if _, err := CollectCommands([]contracts.GatewaySet{{}}); err != nil {
		t.Fatalf("an empty set must be skipped, not fail: %v", err)
	}
}

func TestPrefixingPreservesTheHandler(t *testing.T) {
	cmds, err := CollectCommands([]contracts.GatewaySet{
		{Gateway: fakeContributor{kind: "alpha", paths: [][]string{{"channel", "read"}}}},
	})
	if err != nil || len(cmds) != 1 {
		t.Fatalf("expected one command, got %d (%v)", len(cmds), err)
	}
	out, err := cli.Plain(cmds[0].Run(context.Background(), contracts.Input{}))
	if err != nil || out != "alpha" {
		t.Fatalf("the plugin's own handler must survive prefixing: %q %v", out, err)
	}
}

func TestContributedCommandDispatches(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	cmds, err := CollectCommands([]contracts.GatewaySet{
		{Gateway: fakeContributor{kind: "alpha", paths: [][]string{{"channel", "read"}}}},
	})
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	for _, c := range cmds {
		if addErr := reg.Add(c); addErr != nil {
			t.Fatalf("add: %v", addErr)
		}
	}
	out, err := cli.Plain(reg.Dispatch(context.Background(), []string{"alpha", "channel", "read"}))
	if err != nil {
		t.Fatalf("a contributed command must dispatch: %v", err)
	}
	if out != "alpha" {
		t.Fatalf("the plugin's handler must run, got %q", out)
	}
}
