package host

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backends"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/singleturn"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/statedir"
	"github.com/Herrscherd/herrscher/core/usage"
)

type spendingBackend struct {
	asked *int
}

func (b spendingBackend) Respond(_ context.Context, _ contracts.Prompt, onEvent func(backend.Event)) (string, error) {
	*b.asked++
	onEvent(backend.Event{Kind: "result", InTokens: 10, OutTokens: 6, Cost: 0.5})
	return "You are Rin.", nil
}

func (spendingBackend) Close() error { return nil }

type draftDesk struct {
	drafter soulDrafter
	asked   int
}

func newDraftDesk(t *testing.T, installed bool, spent float64) *draftDesk {
	t.Helper()
	desk := &draftDesk{}
	var plugins []plugin.Plugin
	if installed {
		plugins = append(plugins, plugin.Plugin{
			Manifest: contracts.Manifest{Kind: "fake"},
			Backend: func(context.Context, contracts.PluginConfig) (backend.Backend, error) {
				return spendingBackend{asked: &desk.asked}, nil
			},
		})
	}
	desk.drafter = soulDrafter{
		turns: singleturn.New(singleturn.Needs{
			Backends: func() []plugin.Plugin { return plugins },
			Getenv:   func(string) string { return "" },
		}),
		store:   state.NewState(filepath.Join(t.TempDir(), "state.json")),
		partDir: t.TempDir(),
		day:     func(bool) (float64, error) { return spent, nil },
		log:     slog.New(slog.DiscardHandler),
	}
	return desk
}

func (d *draftDesk) capDayAt(t *testing.T, dollars float64) {
	t.Helper()
	defaults := d.drafter.store.ExecutionDefaults()
	defaults.DayCost = dollars
	if err := d.drafter.store.SetExecutionDefaults(defaults); err != nil {
		t.Fatal(err)
	}
}

func TestASoulDraftWritesItsSpendWithoutASession(t *testing.T) {
	desk := newDraftDesk(t, true, 0)
	text, err := desk.drafter.Draft(t.Context(), "a calm reviewer")
	if err != nil || text != "You are Rin." {
		t.Fatalf("Draft = %q, %v", text, err)
	}
	records, err := usage.Ledger{Dir: statedir.UsageIn(desk.drafter.partDir), Now: time.Now}.Records(usage.Range24h)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Session != "" || records[0].Vendor != "fake" || records[0].Cost != 0.5 {
		t.Fatalf("records = %+v, want the spend of the draft with no session", records)
	}
}

func TestASoulDraftIsRefusedAtTheDayCapBeforeTheTurn(t *testing.T) {
	desk := newDraftDesk(t, true, 5)
	desk.capDayAt(t, 5)
	_, err := desk.drafter.Draft(t.Context(), "a calm reviewer")
	if _, found := errors.AsType[*agent.SoulDayCapError](err); !found {
		t.Fatalf("err = %v, want SoulDayCapError", err)
	}
	if desk.asked != 0 {
		t.Fatal("a turn ran past the day cap")
	}
}

func TestASoulDraftWithoutABackendSaysSo(t *testing.T) {
	_, err := newDraftDesk(t, false, 0).drafter.Draft(t.Context(), "a calm reviewer")
	if !errors.Is(err, backends.ErrNone) {
		t.Fatalf("err = %v, want backends.ErrNone", err)
	}
}

func TestAFamilyIsMountedOnlyWithACommandOfItsOwn(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	if familyMounted(reg, imagesFamily) {
		t.Fatal("familyMounted = true on an empty registry")
	}
	run := func(context.Context, command.Input) (contracts.Result, error) { return contracts.Result{}, nil }
	var failures []error
	family := command.Family(cli.TreeName(imagesFamily, &failures), contracts.RoleMember,
		command.Leaf(cli.TreeName("list", &failures), contracts.EffectRead, run))
	if err := errors.Join(append(failures, reg.MountNative(family))...); err != nil {
		t.Fatal(err)
	}
	if !familyMounted(reg, imagesFamily) {
		t.Fatal("familyMounted = false with a mounted command")
	}
}
