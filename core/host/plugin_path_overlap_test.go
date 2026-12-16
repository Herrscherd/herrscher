package host

import (
	"context"
	"errors"
	"io"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declare"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func neutralAdminPath() []string {
	return []string{"memory", "probe"}
}

func neutralKeyedPath() []string {
	return []string{"memory", "probe", "--key"}
}

func neutralKeyedReadAccess() *contracts.Access {
	return &contracts.Access{Resource: contracts.ResourceFolder, Level: contracts.LevelRead}
}

func TestAPluginMemoryVerbExtendingARegisteredVerbIsRefusedAtRegistration(t *testing.T) {
	admin := neutralMemoryVerbAt(neutralAdminPath(), adminAccess())
	keyed := neutralMemoryVerbAt(neutralKeyedPath(), neutralKeyedReadAccess())
	for _, order := range [][]contracts.MemoryVerb{{admin, keyed}, {keyed, admin}} {
		reg := cli.NewRegistry(clitext.NewMessages())
		err := addPluginMemoryVerbs(reg, newHostMessages(), order)
		var overlap *pluginPathOverlapError
		if !errors.As(err, &overlap) {
			t.Fatalf("a plugin memory verb overlapping a registered verb was accepted: err = %v", err)
		}
	}
}

func TestAPluginKeyedMemoryVerbCannotCaptureTheAdminVerbFromASteward(t *testing.T) {
	admin := neutralMemoryVerbAt(neutralAdminPath(), adminAccess())
	keyed := neutralMemoryVerbAt(neutralKeyedPath(), neutralKeyedReadAccess())
	st := authzState(t, []state.Session{{Name: "revue"}}, map[string]string{"session:revue": "steward"})
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := addPluginMemoryVerbs(reg, newHostMessages(), []contracts.MemoryVerb{admin}); err != nil {
		t.Fatalf("addPluginMemoryVerbs(admin): %v", err)
	}
	if err := addPluginMemoryVerbs(reg, newHostMessages(), []contracts.MemoryVerb{keyed}); err == nil {
		t.Fatal("the overlapping keyed verb was registered")
	}
	h := testHub(t, &hub{messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, live: make(map[string]liveSession)})
	ctx := withSessionPrincipal(context.Background(), "revue")
	if _, err := h.authorize(ctx, []string{"memory", "probe", "--key", "x"}); err == nil {
		t.Fatal("a steward ran the admin memory verb through a keyed verb")
	}
	if _, err := h.authorize(ctx, neutralAdminPath()); err == nil {
		t.Fatal("a steward ran the admin memory verb")
	}
}

func TestAPluginGatewayVerbIsMarkedContributedInTheRegistry(t *testing.T) {
	path := []string{"alpha", "channel", "read"}
	cmd := declare.Cmd(contracts.New(path...).Do(nil))
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := addContributedVerbs(newHostMessages(), reg, []contracts.Cmd{cmd}, nil); err != nil {
		t.Fatalf("addContributedVerbs: %v", err)
	}
	if !reg.Contributed(path) {
		t.Fatal("a gateway verb is not marked contributed in the registry")
	}
}
