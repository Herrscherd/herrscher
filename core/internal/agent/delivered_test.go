package agent

import (
	"context"
	"log/slog"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/declaration"
)

const (
	deliveredSoulName  = "NOTES.md"
	deliveredMCPFile   = "mcp.testbackend"
	deliveredShared    = "readers-shared.md"
	deliveredSharedTxt = "shared text"
)

func declareDelivered(t *testing.T, kind string, owned contracts.OwnedPaths) {
	t.Helper()
	if _, declared := declaration.Of(kind); !declared {
		backendfixture.DeclareOwned(&contracts.Default, kind, owned)
	}
}

func deliveredRoster(t *testing.T) (*Roster, *Store) {
	t.Helper()
	store := NewStore(t.TempDir())
	servers := func(context.Context, string) MCPSource {
		return func() ([]MCPServer, error) { return nil, nil }
	}
	return NewRoster(RosterNeeds{Store: store, MCPServers: servers, Log: slog.New(slog.DiscardHandler)}), store
}

func createDelivered(t *testing.T, store *Store, name, kind string) {
	t.Helper()
	if _, err := store.Create(CreateSpec{Name: name, Soul: "P", Backend: kind}); err != nil {
		t.Fatal(err)
	}
}

func rowsByPath(t *testing.T, rows []Delivery) map[string]Delivery {
	t.Helper()
	byPath := make(map[string]Delivery, len(rows))
	for _, row := range rows {
		byPath[row.Path] = row
	}
	return byPath
}

func TestDeliveredListsTheWorktreePathsOfTheBackendSortedByPath(t *testing.T) {
	const kind = "delivered-sorted"
	declareDelivered(t, kind, contracts.OwnedPaths{Worktree: []string{"zeta.txt", "alpha.txt", "mid/beta.txt"}})
	roster, store := deliveredRoster(t)
	createDelivered(t, store, "rin", kind)
	rows, err := roster.Delivered(t.Context(), "rin")
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, row := range rows {
		paths = append(paths, row.Path)
	}
	if want := []string{"alpha.txt", "mid/beta.txt", "zeta.txt"}; !slices.Equal(paths, want) {
		t.Fatalf("Delivered() paths = %v, want %v", paths, want)
	}
}

func TestDeliveredSourcesTheSoulFileAndIncludesTheSharedTextOnlyWhenItExists(t *testing.T) {
	const kind = "delivered-soul"
	declareDelivered(t, kind, contracts.OwnedPaths{
		Worktree:    []string{deliveredSoulName, userFile, "data.txt"},
		Overwritten: []string{deliveredSoulName, userFile},
	})
	roster, store := deliveredRoster(t)
	createDelivered(t, store, "rin", kind)
	rows, err := roster.Delivered(t.Context(), "rin")
	if err != nil {
		t.Fatal(err)
	}
	byPath := rowsByPath(t, rows)
	if byPath[deliveredSoulName].Source != soulFile {
		t.Fatalf("the soul file source = %q, want %q", byPath[deliveredSoulName].Source, soulFile)
	}
	if len(byPath[deliveredSoulName].Includes) != 0 {
		t.Fatalf("the soul file includes %v without shared text", byPath[deliveredSoulName].Includes)
	}
	if byPath[userFile].Source != "" || byPath["data.txt"].Source != "" {
		t.Fatalf("only the soul file carries a source, got %+v", byPath)
	}
	if err := store.SetSharedSoul(userFile, deliveredSharedTxt); err != nil {
		t.Fatal(err)
	}
	rows, err = roster.Delivered(t.Context(), "rin")
	if err != nil {
		t.Fatal(err)
	}
	if got := rowsByPath(t, rows)[deliveredSoulName].Includes; !slices.Equal(got, []string{userInclude}) {
		t.Fatalf("the soul file includes = %v, want %v", got, []string{userInclude})
	}
}

func TestDeliveredOmitsTheSourceWhenNoMarkdownFileCarriesTheSoul(t *testing.T) {
	const kind = "delivered-no-soul"
	declareDelivered(t, kind, contracts.OwnedPaths{Worktree: []string{"config.toml", "hook.json"}})
	roster, store := deliveredRoster(t)
	createDelivered(t, store, "rin", kind)
	rows, err := roster.Delivered(t.Context(), "rin")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.Source != "" || row.Includes != nil {
			t.Fatalf("row %q carries %+v without a soul file", row.Path, row)
		}
	}
}

func TestDeliveredNamesTheReadersOfAPathOnlyWhenTwoBackendsReadIt(t *testing.T) {
	const kindOne, kindTwo = "delivered-reader-one", "delivered-reader-two"
	shared := contracts.OwnedPaths{Worktree: []string{deliveredShared, "only-one.txt"}, Overwritten: []string{deliveredShared}}
	declareDelivered(t, kindOne, shared)
	declareDelivered(t, kindTwo, contracts.OwnedPaths{Worktree: []string{deliveredShared}, Overwritten: []string{deliveredShared}})
	roster, store := deliveredRoster(t)
	createDelivered(t, store, "rin", kindOne)
	rows, err := roster.Delivered(t.Context(), "rin")
	if err != nil {
		t.Fatal(err)
	}
	byPath := rowsByPath(t, rows)
	if want := []string{kindOne, kindTwo}; !slices.Equal(byPath[deliveredShared].Readers, want) {
		t.Fatalf("the readers of %s = %v, want %v", deliveredShared, byPath[deliveredShared].Readers, want)
	}
	if byPath["only-one.txt"].Readers != nil {
		t.Fatalf("a path read by one backend names readers %v", byPath["only-one.txt"].Readers)
	}
}

func TestDeliveredGivesTheMCPServerCountOnlyOnTheMCPFile(t *testing.T) {
	const kind = "delivered-mcp"
	declareDelivered(t, kind, contracts.OwnedPaths{Worktree: []string{deliveredMCPFile, "plain.txt"}})
	roster, store := deliveredRoster(t)
	createDelivered(t, store, "rin", kind)
	rows, err := roster.Delivered(t.Context(), "rin")
	if err != nil {
		t.Fatal(err)
	}
	byPath := rowsByPath(t, rows)
	if servers := byPath[deliveredMCPFile].Servers; servers == nil || *servers != 0 {
		t.Fatalf("the MCP file servers = %v, want a count of 0", servers)
	}
	if byPath["plain.txt"].Servers != nil {
		t.Fatalf("a file that is not the MCP file names a server count")
	}
}

func TestDeliveredGivesThePermissionModeOnlyOnTheSettingsFile(t *testing.T) {
	const kind = "delivered-permission"
	declareDelivered(t, kind, contracts.OwnedPaths{
		Worktree: []string{settingsFile, "other.json"},
		Merged: []contracts.MergedFile{
			{Path: settingsFile, Lists: []string{"permissions.allow"}},
			{Path: "other.json", Lists: []string{"hooks"}},
		},
	})
	roster, store := deliveredRoster(t)
	createDelivered(t, store, "rin", kind)
	rows, err := roster.Delivered(t.Context(), "rin")
	if err != nil {
		t.Fatal(err)
	}
	byPath := rowsByPath(t, rows)
	if byPath[settingsFile].Permission != "acceptEdits" {
		t.Fatalf("the settings permission = %q, want the mode the agent writes", byPath[settingsFile].Permission)
	}
	if byPath["other.json"].Permission != "" {
		t.Fatalf("a file without permission lists names %q", byPath["other.json"].Permission)
	}
}

func TestDeliveredOfAnAgentWithoutABackendIsEmpty(t *testing.T) {
	roster, store := deliveredRoster(t)
	createDelivered(t, store, "rin", "")
	rows, err := roster.Delivered(t.Context(), "rin")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("Delivered() = %+v, want none without a backend", rows)
	}
}

func TestDeliveredOfAnUnknownAgentIsNotFound(t *testing.T) {
	roster, _ := deliveredRoster(t)
	if _, err := roster.Delivered(t.Context(), "ghost"); err == nil {
		t.Fatal("Delivered() of an unknown agent must fail")
	}
}
