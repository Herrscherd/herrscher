package atomicfile

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	updaterFlagEnv   = "ATOMICFILE_UPDATER_CHILD"
	updaterFile      = "defaults.json"
	updaterProcesses = 4
	updaterRounds    = 40
)

func TestUpdateWritesNothingWhenTheContentIsUnchanged(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, updaterFile)
	if err := os.WriteFile(path, []byte("kept\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	err := Update(context.Background(), path, 0o600, func(current []byte) ([]byte, error) {
		return current, nil
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Fatalf("mode = %v after an unchanged Update, want 0640: the file was rewritten", info.Mode().Perm())
	}
}

func TestUpdateCreatesNothingWhenTheContentIsUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), updaterFile)
	err := Update(context.Background(), path, 0o600, func(current []byte) ([]byte, error) {
		return current, nil
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("Update created a missing file with unchanged content: %v", err)
	}
}

func TestUpdateKeepsEveryChangeAcrossProcesses(t *testing.T) {
	dir := t.TempDir()
	errs := make(chan error, updaterProcesses)
	for range updaterProcesses {
		go func() {
			errs <- runUpdaterProcess(t.Context(), dir)
		}()
	}
	for range updaterProcesses {
		if err := <-errs; err != nil {
			t.Fatalf("updater process: %v", err)
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, updaterFile))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if lines := strings.Count(string(raw), "\n"); lines != updaterProcesses*updaterRounds {
		t.Fatalf("file holds %d changes, want %d: a change from another process was lost", lines, updaterProcesses*updaterRounds)
	}
}

func runUpdaterProcess(ctx context.Context, dir string) error {
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestUpdaterProcess$")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), updaterFlagEnv+"=1")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%w: %s", err, out.String())
	}
	return nil
}

func TestUpdaterProcess(t *testing.T) {
	if os.Getenv(updaterFlagEnv) != "1" {
		t.Skip("helper process of TestUpdateKeepsEveryChangeAcrossProcesses")
	}
	for round := range updaterRounds {
		entry := fmt.Sprintf("process %d round %d\n", os.Getpid(), round)
		err := Update(context.Background(), updaterFile, 0o600, func(current []byte) ([]byte, error) {
			return append(bytes.Clone(current), entry...), nil
		})
		if err != nil {
			t.Fatalf("Update round %d: %v", round, err)
		}
	}
}
