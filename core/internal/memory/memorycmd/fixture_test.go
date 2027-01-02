package memorycmd_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	contractsmemory "github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/memory/memorycmd"
)

var (
	errClosedMemory = errors.New("closed memory")
	errLedgerDown   = errors.New("ledger down")
)

const ledgerPath = "/state/memory-recalls.json"

type plainMemory struct {
	found    []contractsmemory.Node
	nodes    map[string]contractsmemory.Node
	recorded []contractsmemory.Node
	query    contractsmemory.Query
	unlinked [2]string
}

func (m *plainMemory) Recall(_ context.Context, key string, _ int) (contractsmemory.Subgraph, error) {
	node, ok := m.nodes[key]
	if !ok {
		return contractsmemory.Subgraph{}, fmt.Errorf("no node at %q: %w", key, fs.ErrNotExist)
	}
	return contractsmemory.Subgraph{Root: node}, nil
}

func (m *plainMemory) Record(_ context.Context, node contractsmemory.Node) error {
	m.recorded = append(m.recorded, node)
	return nil
}

func (m *plainMemory) Search(_ context.Context, query contractsmemory.Query) ([]contractsmemory.Node, error) {
	m.query = query
	return m.found, nil
}

func (*plainMemory) Links(context.Context, string, string, string) error { return nil }

func (m *plainMemory) Unlink(_ context.Context, from, to string) error {
	m.unlinked = [2]string{from, to}
	return nil
}

func (*plainMemory) Close() error { return nil }

type fullMemory struct {
	plainMemory

	place   contractsmemory.Location
	deleted string
}

func (m *fullMemory) Locate(context.Context, string) (contractsmemory.Location, error) {
	return m.place, nil
}

func (m *fullMemory) Delete(_ context.Context, key string) error {
	m.deleted = key
	return nil
}

type heldLedger struct {
	counts memory.Counts
	down   bool
}

func (l *heldLedger) Read() (memory.Counts, error) {
	if l.down {
		return memory.Counts{}, errLedgerDown
	}
	return l.counts, nil
}

func (l *heldLedger) Change(_ context.Context, edit func(*memory.Counts)) error {
	if l.down {
		return errLedgerDown
	}
	edit(&l.counts)
	return nil
}

type heldSettings struct {
	settings memory.RecallSettings
	changes  int
	broken   error
}

func (s *heldSettings) Read() (memory.RecallSettings, error) {
	if s.broken != nil {
		return memory.RecallSettings{}, s.broken
	}
	return s.settings, nil
}

func (s *heldSettings) Change(_ context.Context, edit func(*memory.RecallSettings)) error {
	if s.broken != nil {
		return s.broken
	}
	s.changes++
	edit(&s.settings)
	return nil
}

const testRecallFloor = 300

type rig struct {
	registry *cli.Registry
	ledger   *heldLedger
	settings *heldSettings
	lent     int
	lang     i18n.Language
}

func newRig(t *testing.T, held contractsmemory.Memory, change ...func(*memorycmd.Needs)) *rig {
	t.Helper()
	built := &rig{registry: cli.NewRegistry(clitext.NewMessages()), ledger: &heldLedger{}, settings: &heldSettings{}, lang: i18n.English}
	open := func(context.Context) error { return nil }
	needs := memorycmd.Needs{
		Messages: clitext.NewMessages(),
		Language: func() i18n.Language { return built.lang },
		Lend: func(_ context.Context, use func(contractsmemory.Memory) (contracts.Result, error)) (contracts.Result, error) {
			built.lent++
			return use(held)
		},
		MayRead:  open,
		MayWrite: open,
		Shelf: memory.NewShelf(memory.Needs{
			Ledger: built.ledger,
			Now:    func() time.Time { return time.Date(2026, 12, 22, 9, 30, 0, 0, time.UTC) },
			Log:    slog.New(slog.DiscardHandler),
		}),
		LedgerPath:  ledgerPath,
		Settings:    built.settings,
		Ledger:      built.ledger.Read,
		RecallFloor: testRecallFloor,
	}
	for _, apply := range change {
		apply(&needs)
	}
	if err := memorycmd.Mount(built.registry, needs); err != nil {
		t.Fatalf("Mount: %v", err)
	}
	return built
}

func (r *rig) run(ctx context.Context, argv ...string) (string, error) {
	argv = append([]string{memorycmd.FamilyName}, argv...)
	result, err := r.registry.Dispatch(ctx, argv)
	return cli.Render(clitext.NewMessages(), result, err, r.registry.WantsJSON(argv), r.lang)
}

func (r *rig) must(t *testing.T, argv ...string) string {
	t.Helper()
	shown, err := r.run(t.Context(), argv...)
	if err != nil {
		t.Fatalf("memory %v: %v", argv, err)
	}
	return shown
}
