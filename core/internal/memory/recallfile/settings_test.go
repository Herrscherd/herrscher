package recallfile_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/memory/recallfile"
)

func settingsIn(t *testing.T) (recallfile.SettingsFile, string) {
	t.Helper()
	dir := t.TempDir()
	return recallfile.SettingsBeside(filepath.Join(dir, "state.json")), filepath.Join(dir, "memory-recall-settings.json")
}

func writeSettings(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsLiveBesideTheStateFile(t *testing.T) {
	settings, path := settingsIn(t)
	if settings.Path() != path {
		t.Fatalf("Path() = %s, want %s", settings.Path(), path)
	}
}

func TestSettingsGiveBackWhatWasChanged(t *testing.T) {
	settings, _ := settingsIn(t)
	if err := settings.Change(t.Context(), func(s *memory.RecallSettings) { s.Items, s.Tokens = 7, 350 }); err != nil {
		t.Fatalf("Change: %v", err)
	}
	got, err := settings.Read()
	if err != nil || got != (memory.RecallSettings{Items: 7, Tokens: 350}) {
		t.Fatalf("Read() = %+v, %v, want what was changed", got, err)
	}
}

func TestSettingsMissingFileHoldsNothing(t *testing.T) {
	settings, _ := settingsIn(t)
	got, err := settings.Read()
	if err != nil || got != (memory.RecallSettings{}) {
		t.Fatalf("Read() = %+v, %v, want nothing set", got, err)
	}
}

func TestSettingsZeroLeavesNoField(t *testing.T) {
	settings, path := settingsIn(t)
	if err := settings.Change(t.Context(), func(s *memory.RecallSettings) { s.Items, s.Tokens = 3, 0 }); err != nil {
		t.Fatalf("Change: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "budgetTokens") {
		t.Fatalf("the file %s keeps a zero budget", raw)
	}
	var stored map[string]any
	if err := json.Unmarshal(raw, &stored); err != nil || stored["items"] != float64(3) {
		t.Fatalf("the file holds %s, want the items only", raw)
	}
}

func TestSettingsRefuseWhatIsNotASetting(t *testing.T) {
	cases := map[string]string{
		"an unknown field":      `{"items":2,"colour":"red"}`,
		"a negative items":      `{"items":-1}`,
		"a negative budget":     `{"budgetTokens":-4}`,
		"data after the object": `{"items":2} {"items":3}`,
		"a value not a number":  `{"items":"two"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			settings, path := settingsIn(t)
			writeSettings(t, path, body)
			_, err := settings.Read()
			broken, ok := errors.AsType[*memory.SettingsError](err)
			if !ok || broken.Path != path {
				t.Fatalf("Read() error = %v, want a settings error naming %s", err, path)
			}
		})
	}
}

func TestSettingsRefuseAnUnreadableFile(t *testing.T) {
	settings, path := settingsIn(t)
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	_, err := settings.Read()
	if _, ok := errors.AsType[*memory.SettingsError](err); !ok {
		t.Fatalf("Read() of a directory = %v, want a settings error", err)
	}
}

func TestSettingsWithoutAStateFileAreInvalid(t *testing.T) {
	err := recallfile.SettingsBeside("").Change(t.Context(), func(*memory.RecallSettings) {})
	if !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("Change on no file = %v, want fs.ErrInvalid", err)
	}
}

func TestTheLedgerKeepsTheUsedTokensOfTheLastMemoryBlock(t *testing.T) {
	ledger := ledgerIn(t)
	used := 212
	if err := ledger.Change(t.Context(), func(counts *memory.Counts) { counts.Used = &used }); err != nil {
		t.Fatalf("Change: %v", err)
	}
	counts, err := ledger.Read()
	if err != nil || counts.Used == nil || *counts.Used != 212 {
		t.Fatalf("Read() used = %v, %v, want 212", counts.Used, err)
	}
}

func TestTheLedgerHoldsNoUsedTokensUntilATurnReceivesOne(t *testing.T) {
	counts, err := ledgerIn(t).Read()
	if err != nil || counts.Used != nil {
		t.Fatalf("Read() used = %v, %v, want none", counts.Used, err)
	}
}
