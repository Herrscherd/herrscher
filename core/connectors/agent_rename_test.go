package connectors

import (
	"bytes"
	"context"
	"os"
	"slices"
	"testing"
	"time"
)

const renameFamily = "notes"

func renameCatalogue(t *testing.T, instances ...Instance) (string, Catalog) {
	t.Helper()
	partDir := t.TempDir()
	catalog := Open(partDir, renameFamily)
	for _, instance := range instances {
		if err := catalog.Add(t.Context(), instance, nil, ""); err != nil {
			t.Fatalf("add %s: %v", instance.Name, err)
		}
	}
	return partDir, catalog
}

func loadedInstance(t *testing.T, catalog Catalog, name string) Instance {
	t.Helper()
	instance, err := catalog.Find(name)
	if err != nil {
		t.Fatalf("find %s: %v", name, err)
	}
	return instance
}

func renamer(partDir string, families ...string) AgentRenamer {
	return AgentRenamer{PartDir: partDir, Families: func() []string { return families }}
}

func TestRenameAgentMovesItsAccessAndKeepsTheRest(t *testing.T) {
	partDir, catalog := renameCatalogue(t, Instance{
		Name:     "box",
		Kind:     "imap",
		Folders:  []string{"inbox"},
		Default:  AccessRead,
		Agents:   map[string]Access{"rin": AccessNone, "other": AccessWrite},
		Settings: map[string]string{"host": "notes.example.test"},
	})

	if err := renamer(partDir, renameFamily).RenameAgent(t.Context(), "rin", "ren"); err != nil {
		t.Fatalf("RenameAgent: %v", err)
	}

	got := loadedInstance(t, catalog, "box")
	if got.AccessOf("ren") != AccessNone {
		t.Fatalf("ren holds %v, want the restricted access rin held", got.AccessOf("ren"))
	}
	if _, kept := got.Agents["rin"]; kept {
		t.Fatal("the old name must leave the table")
	}
	if got.Agents["other"] != AccessWrite || got.Default != AccessRead {
		t.Fatalf("other agents or default changed: %+v", got)
	}
	if got.Settings["host"] != "notes.example.test" || !slices.Equal(got.Folders, []string{"inbox"}) {
		t.Fatalf("settings or folders changed: %+v", got)
	}
}

func TestRenameAgentReplacesAStaleEntryUnderTheNewName(t *testing.T) {
	partDir, catalog := renameCatalogue(t, Instance{
		Name:    "box",
		Kind:    "imap",
		Default: AccessWrite,
		Agents:  map[string]Access{"rin": AccessRead, "ren": AccessNone},
	})

	if err := renamer(partDir, renameFamily).RenameAgent(t.Context(), "rin", "ren"); err != nil {
		t.Fatalf("RenameAgent: %v", err)
	}

	got := loadedInstance(t, catalog, "box")
	if got.AccessOf("ren") != AccessRead || len(got.Agents) != 1 {
		t.Fatalf("agents = %+v, want ren to hold read and nothing else", got.Agents)
	}
}

func TestRenameAgentDropsAStaleEntryWhenTheAgentHasNone(t *testing.T) {
	partDir, catalog := renameCatalogue(t, Instance{
		Name:    "box",
		Kind:    "imap",
		Default: AccessWrite,
		Agents:  map[string]Access{"ren": AccessNone},
	})

	if err := renamer(partDir, renameFamily).RenameAgent(t.Context(), "rin", "ren"); err != nil {
		t.Fatalf("RenameAgent: %v", err)
	}

	got := loadedInstance(t, catalog, "box")
	if len(got.Agents) != 0 || got.AccessOf("ren") != AccessWrite {
		t.Fatalf("ren = %+v, want the default write and no entry", got.Agents)
	}
}

func TestRenameAgentWritesNothingWhenNothingNamesTheAgent(t *testing.T) {
	partDir, catalog := renameCatalogue(t, Instance{Name: "box", Kind: "imap", Agents: map[string]Access{"other": AccessRead}})
	before, err := os.ReadFile(catalog.file())
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(catalog.file(), old, old); err != nil {
		t.Fatal(err)
	}

	if err := renamer(partDir, renameFamily).RenameAgent(t.Context(), "rin", "ren"); err != nil {
		t.Fatalf("RenameAgent: %v", err)
	}

	info, err := os.Stat(catalog.file())
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(catalog.file())
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(old) || !bytes.Equal(after, before) {
		t.Fatal("a rename that changes nothing must not write the catalogue")
	}
}

func TestRenameAgentNeverTouchesTheAllAgentsName(t *testing.T) {
	partDir, catalog := renameCatalogue(t, Instance{Name: "box", Kind: "imap", Default: AccessRead, Agents: map[string]Access{AllAgents: AccessWrite}})

	if err := renamer(partDir, renameFamily).RenameAgent(t.Context(), AllAgents, "ren"); err != nil {
		t.Fatalf("RenameAgent: %v", err)
	}
	got := loadedInstance(t, catalog, "box")
	if got.Default != AccessRead || got.Agents[AllAgents] != AccessWrite || len(got.Agents) != 1 {
		t.Fatalf("instance = %+v, want the default and the all-agents entry untouched", got)
	}
}

func TestRenameAgentCreatesNoCatalogueForAFamilyWithoutOne(t *testing.T) {
	partDir := t.TempDir()

	if err := renamer(partDir, renameFamily).RenameAgent(t.Context(), "rin", "ren"); err != nil {
		t.Fatalf("RenameAgent: %v", err)
	}
	if _, err := os.Stat(DirOf(partDir, renameFamily)); !os.IsNotExist(err) {
		t.Fatalf("stat catalogue directory = %v, want none created", err)
	}
}

func TestRenameAgentRestoresTheFamiliesAlreadyWritten(t *testing.T) {
	partDir, catalog := renameCatalogue(t, Instance{Name: "box", Kind: "imap", Agents: map[string]Access{"rin": AccessRead}})
	before, err := os.ReadFile(catalog.file())
	if err != nil {
		t.Fatal(err)
	}
	broken := Open(partDir, "drive")
	if err := os.MkdirAll(broken.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(broken.file(), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}

	err = renamer(partDir, renameFamily, "drive").RenameAgent(t.Context(), "rin", "ren")
	if err == nil {
		t.Fatal("RenameAgent must fail when a later family cannot be read")
	}
	after, readErr := os.ReadFile(catalog.file())
	if readErr != nil {
		t.Fatal(readErr)
	}
	if !bytes.Equal(after, before) {
		t.Fatalf("the written family holds %s, want its content back exactly", after)
	}
}

func TestRestoreRunsEvenWhenTheContextIsCancelled(t *testing.T) {
	partDir, catalog := renameCatalogue(t, Instance{Name: "box", Kind: "imap", Agents: map[string]Access{"rin": AccessRead}})
	before, err := os.ReadFile(catalog.file())
	if err != nil {
		t.Fatal(err)
	}
	if err := renamer(partDir, renameFamily).RenameAgent(t.Context(), "rin", "ren"); err != nil {
		t.Fatalf("RenameAgent: %v", err)
	}
	written := snapshot{catalog: catalog, before: before, changed: true}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	_, release, err := catalog.hold(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- restoreAll(cancelled, []snapshot{written}) }()
	select {
	case err := <-done:
		release()
		t.Fatalf("restore gave up while another holder kept the lock: %v", err)
	case <-time.After(restoreContention):
	}
	release()
	if err := <-done; err != nil {
		t.Fatalf("restoreAll: %v", err)
	}
	restored, err := os.ReadFile(catalog.file())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(restored, before) {
		t.Fatal("a cancelled restore must still put the catalogue back")
	}
}

const restoreContention = 500 * time.Millisecond
