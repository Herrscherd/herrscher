package provision_test

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/provisionview"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/foldertest"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/launchtest"
)

func TestMain(m *testing.M) {
	backendfixture.Declare(&plugin.Default)
	backendfixture.DeclareVendors(&plugin.Default)
	os.Exit(gitenvtest.RunMain(m))
}

type bench struct {
	store *state.State
	world *launchtest.World
	needs provision.Needs
}

func newBench(t *testing.T, profiles string) *bench {
	t.Helper()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	foldertest.DeclareServers(t, store, "roblox")
	world := &launchtest.World{Profiles: map[string]launch.Profile{"roblox": {Vendor: "banyan"}}}
	return &bench{store: store, world: world, needs: provision.Needs{
		Agents: foldertest.Agents(t, agent.CreateSpec{Name: "roblox", Soul: "PERSONA", Backend: "banyan"}, profiles),
		Sessions: provisionview.Sessions{
			Store:   store,
			Vendors: launch.New(world.Needs("banyan")),
			Gated:   approval.Gates(func(string) error { return nil }).Gated,
		},
		Source:   foldertest.Source(t, store),
		Recorded: foldertest.Source(t, store),
		Messages: clitext.NewMessages(),
		Log:      slog.New(slog.DiscardHandler),
	}}
}

func (b *bench) desk() *provision.Desk {
	return provision.New(b.needs)
}

func (b *bench) add(t *testing.T, sess state.Session) {
	t.Helper()
	sess.Person, sess.Approvals = authz.LocalPersonID, approval.ModeBypass.String()
	if err := b.store.AddSessionInSlot(sess, nil); err != nil {
		t.Fatal(err)
	}
}

func (b *bench) provisionChild(t *testing.T, parent string) (string, provision.Outcome, error) {
	t.Helper()
	folder := t.TempDir()
	outcome, err := b.desk().Provision(t.Context(), provision.Request{
		Session: provision.Session{Name: "child", Agent: "roblox", Parent: parent, Folder: folder},
		Launch:  launchingBanyan,
	})
	return folder, outcome, err
}

func launchingBanyan(context.Context, agent.Agent) (provision.Launch, error) {
	return provision.Launch{Kind: "banyan"}, nil
}

func speaking(lang i18n.Language) func() i18n.Language {
	return func() i18n.Language { return lang }
}

type farHosts struct {
	failOnce error

	mu       sync.Mutex
	attempts int
}

func (f *farHosts) MaterializeMCP(_ context.Context, host, _ string, _ agent.MCPSelection, _ string) error {
	if host != "far" {
		return fmt.Errorf("unknown host %q", host)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attempts++
	err := f.failOnce
	f.failOnce = nil
	return err
}

func (*farHosts) Materialize(_ context.Context, host string, _ agent.Agent, _ string) error {
	return fmt.Errorf("no agent runs on %q in these tests", host)
}
