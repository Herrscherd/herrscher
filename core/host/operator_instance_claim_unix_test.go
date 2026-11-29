//go:build unix

package host

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func openAccessRuntime(t *testing.T) RuntimeLayout {
	t.Helper()
	layout := testRuntime(t)
	if err := os.Chmod(layout.Dir(), 0o777); err != nil {
		t.Fatal(err)
	}
	return layout
}

func stateWithStoredID(t *testing.T, instID string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	store, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetInstanceID(instID); err != nil {
		t.Fatal(err)
	}
	return path
}

func ownedStateRegistry(t *testing.T, path, instID string, layout RuntimeLayout) error {
	t.Helper()
	_, err := NewRegistry(t.Context(), clitext.NewMessages(), NewMessages(), nil, Options{Runtime: layout, StatePath: path, Instance: IDSetting{Value: instID}, Warnings: io.Discard, OwnsState: true})
	return err
}

func TestARegistryThatOwnsAStateWithAStoredIDBuildsOnAnOpenAccessRuntimeDir(t *testing.T) {
	path := stateWithStoredID(t, "inst")
	if err := ownedStateRegistry(t, path, "", openAccessRuntime(t)); err != nil {
		t.Fatalf("registry over a stored id with a 0777 runtime dir = %v, want it built", err)
	}
}

func TestARegistryThatOwnsAStateWithAStoredIDBuildsWhileAnotherDaemonHoldsTheID(t *testing.T) {
	path := stateWithStoredID(t, "inst")
	layout := testRuntime(t)
	release, err := lockInstance(newHostMessages(), layout, "inst")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := ownedStateRegistry(t, path, "", layout); err != nil {
		t.Fatalf("registry over a stored id held by another daemon = %v, want it built", err)
	}
}

func absentRuntime(t *testing.T) RuntimeLayout {
	t.Helper()
	layout, err := RuntimeAt(filepath.Join(testRuntime(t).Dir(), "missing", "run"))
	if err != nil {
		t.Fatal(err)
	}
	return layout
}

type unusableRuntime struct {
	mode     os.FileMode
	needsUID bool
}

func unusableRuntimes() map[string]unusableRuntime {
	return map[string]unusableRuntime{
		"open to others (0777)":    {mode: 0o777},
		"open to the group (0755)": {mode: 0o755},
		"read only (0500)":         {mode: 0o500, needsUID: true},
	}
}

func chmodRuntime(t *testing.T, layout RuntimeLayout, unusable unusableRuntime) {
	t.Helper()
	if unusable.needsUID && os.Geteuid() == 0 {
		t.Skip("root writes into a 0500 directory")
	}
	if err := os.Chmod(layout.Dir(), unusable.mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(layout.Dir(), 0o700); err != nil {
			t.Error(err)
		}
	})
}

func TestARegistryThatOwnsAFreshStateWritesItsConfiguredIDWhenTheRuntimeDirCannotBeCreated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := ownedStateRegistry(t, path, "inst", absentRuntime(t)); err != nil {
		t.Fatalf("registry over a fresh state with an uncreatable runtime dir = %v, want it built", err)
	}
	if stored := loadForMigration(t, path).InstanceID; stored != "inst" {
		t.Fatalf("stored id = %q, want inst", stored)
	}
}

func TestARegistryThatOwnsAFreshStateWritesItsConfiguredIDWhenTheRuntimeDirIsUnusableForTheLock(t *testing.T) {
	for name, unusable := range unusableRuntimes() {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state.json")
			layout := testRuntime(t)
			chmodRuntime(t, layout, unusable)
			if err := ownedStateRegistry(t, path, "inst", layout); err != nil {
				t.Fatalf("registry over a fresh state with an unusable runtime dir = %v, want it built", err)
			}
			if stored := loadForMigration(t, path).InstanceID; stored != "inst" {
				t.Fatalf("stored id = %q, want inst", stored)
			}
		})
	}
}

func TestARegistryThatOwnsAFreshStateWritesNoIDWhenADaemonOfThatIDAnswersOnAnUnusableRuntimeDir(t *testing.T) {
	for name, unusable := range unusableRuntimes() {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state.json")
			layout := testRuntime(t)
			var config net.ListenConfig
			listener, err := config.Listen(t.Context(), "unix", CommandSocketPathIn(layout, "inst"))
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if closeErr := listener.Close(); closeErr != nil {
					t.Error(closeErr)
				}
			}()
			chmodRuntime(t, layout, unusable)
			err = ownedStateRegistry(t, path, "inst", layout)
			if !errors.Is(err, errSocketTaken) {
				t.Fatalf("registry over a fresh state while a daemon of that id answers = %v, want the socket refused", err)
			}
			if text := err.Error(); !strings.Contains(text, "Stop that daemon, or pick another instance id with HERRSCHER_INSTANCE_ID") || strings.Contains(text, "--instance") {
				t.Errorf("refusal = %q, want the HERRSCHER_INSTANCE_ID remedy and no --instance", text)
			}
			if stored := loadForMigration(t, path).InstanceID; stored != "" {
				t.Fatalf("a refused registry wrote the id %q", stored)
			}
		})
	}
}

func symlinkedRuntime(t *testing.T) (RuntimeLayout, RuntimeLayout) {
	t.Helper()
	target := testRuntime(t)
	link := filepath.Join(testRuntime(t).Dir(), "run")
	if err := os.Symlink(target.Dir(), link); err != nil {
		t.Fatal(err)
	}
	layout, err := RuntimeAt(link)
	if err != nil {
		t.Fatal(err)
	}
	return layout, target
}

func TestAFreshStateRefusedOnASymlinkedRuntimeDirNamesTheDirectoryAndTheEnvRemedy(t *testing.T) {
	layout, target := symlinkedRuntime(t)
	answeringListener(t, CommandSocketPathIn(target, "inst"))
	err := ownedStateRegistry(t, filepath.Join(t.TempDir(), "state.json"), "inst", layout)
	if !errors.Is(err, errSocketTaken) {
		t.Fatalf("registry on a symlinked runtime dir with a listener = %v, want the socket refused", err)
	}
	wants := map[i18n.Language][]string{
		i18n.English: {"herrscher does not own", "symbolic link", "HERRSCHER_INSTANCE_ID"},
		i18n.French:  {"n'appartient pas à herrscher", "lien symbolique", "HERRSCHER_INSTANCE_ID"},
	}
	for lang, parts := range wants {
		text := NewMessages().Localize(clitext.NewMessages(), lang, err).Error()
		for _, part := range parts {
			if !strings.Contains(text, part) {
				t.Errorf("%s text = %q, want %q", lang, text, part)
			}
		}
		if strings.Contains(text, "--instance") || strings.Contains(text, "same instance") || strings.Contains(text, "même instance") {
			t.Errorf("%s text = %q, want no --instance remedy nor the same-instance guess", lang, text)
		}
	}
}
