package settings_test

import (
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/settings"
)

func TestTwoWritersOfTheEnvFileLoseNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "herrscher.env")
	variables := settings.NewVariables(settings.Places{File: func() string { return path }, Vault: func() string { return filepath.Join(dir, "vault") }})
	const writers = 16
	var running sync.WaitGroup
	for writer := range writers {
		running.Go(func() {
			if _, err := variables.Set(t.Context(), "HERRSCHER_WRITER_"+strconv.Itoa(writer), "1"); err != nil {
				t.Errorf("Set by writer %d: %v", writer, err)
			}
		})
	}
	running.Wait()
	held, err := variables.All(t.Context())
	if err != nil || len(held) != writers {
		t.Fatalf("the file holds %d variables, %v, want %d", len(held), err, writers)
	}
}

func TestClearOfAnAbsentVariableWritesNoValue(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "herrscher.env")
	if err := os.WriteFile(path, []byte("A=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	variables := settings.NewVariables(settings.Places{File: func() string { return path }, Vault: func() string { return filepath.Join(dir, "vault") }})
	if _, err := variables.Clear(t.Context(), "B"); err != nil {
		t.Fatalf("Clear of an absent variable: %v", err)
	}
	if held, err := variables.All(t.Context()); err != nil || len(held) != 1 || held[0].Key != "A" {
		t.Fatalf("the file holds %+v, %v, want A alone", held, err)
	}
}
