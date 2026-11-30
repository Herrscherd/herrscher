//go:build unix

package host

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/filelock"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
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

func (u unusableRuntime) cause(layout RuntimeLayout) string {
	if u.mode&0o200 == 0 {
		return layout.Lock("inst")
	}
	return "chmod 700 " + layout.Dir()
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
			answeringListener(t, CommandSocketPathIn(layout, "inst"))
			chmodRuntime(t, layout, unusable)
			assertTakenSocketRefusal(t, ownedStateRegistry(t, path, "inst", layout), unusable.cause(layout))
			assertNoIDWritten(t, path)
		})
	}
}

func assertTakenSocketRefusal(t *testing.T, err error, cause string) {
	t.Helper()
	if !errors.Is(err, errSocketTaken) {
		t.Fatalf("registry over a fresh state while a daemon of that id answers = %v, want the socket refused", err)
	}
	if text := err.Error(); !strings.Contains(text, "Stop that daemon, or pick another instance id with HERRSCHER_INSTANCE_ID") || strings.Contains(text, "--instance") {
		t.Errorf("refusal = %q, want the HERRSCHER_INSTANCE_ID remedy and no --instance", text)
	}
	assertRefusalNamesCause(t, err, cause)
}

func assertRefusalNamesCause(t *testing.T, err error, cause string) {
	t.Helper()
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		if text := NewMessages().Localize(clitext.NewMessages(), lang, err).Error(); !strings.Contains(text, cause) {
			t.Errorf("%s refusal = %q, want it to name the runtime dir problem %q", lang, text, cause)
		}
	}
}

func symlinkedRuntime(t *testing.T) RuntimeLayout {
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
	return layout
}

func assertNoIDWritten(t *testing.T, path string) {
	t.Helper()
	if stored := loadForMigration(t, path).InstanceID; stored != "" {
		t.Fatalf("a refused registry wrote the id %q", stored)
	}
}

func TestAFreshStateOnASymlinkedRuntimeDirIsRefusedWithTheUnsafeDirTextWithoutProbing(t *testing.T) {
	layout := symlinkedRuntime(t)
	path := filepath.Join(t.TempDir(), "state.json")
	err := ownedStateRegistry(t, path, "inst", layout)
	unsafe, isUnsafe := errors.AsType[*runtimedir.UnsafeError](err)
	if !isUnsafe || unsafe.Kind != runtimedir.KindSymlink {
		t.Fatalf("registry on a symlinked runtime dir = %v, want the symlink refusal", err)
	}
	assertNoIDWritten(t, path)
	wants := map[i18n.Language]string{
		i18n.English: "it is a symbolic link",
		i18n.French:  "lien symbolique",
	}
	for lang, want := range wants {
		if text := NewMessages().Localize(clitext.NewMessages(), lang, err).Error(); !strings.Contains(text, want) || strings.Contains(text, "--instance") {
			t.Errorf("%s text = %q, want %q and no --instance", lang, text, want)
		}
	}
}

func TestAFreshStateWithASymlinkedInstanceLockInAPrivateRuntimeDirIsRefused(t *testing.T) {
	layout := testRuntime(t)
	if err := os.Symlink(filepath.Join(t.TempDir(), "elsewhere"), layout.Lock("inst")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "state.json")
	if err := ownedStateRegistry(t, path, "inst", layout); !errors.Is(err, filelock.ErrSymlink) {
		t.Fatalf("registry with a symlinked instance lock = %v, want the symlink refusal", err)
	}
	assertNoIDWritten(t, path)
}

func TestAFreshStateOnAnOpenRuntimeDirIsRefusedWhenALiveSocketCannotBeProbed(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root dials a 0000 socket")
	}
	layout := testRuntime(t)
	socket := CommandSocketPathIn(layout, "inst")
	answeringListener(t, socket)
	if err := os.Chmod(socket, 0); err != nil {
		t.Fatal(err)
	}
	chmodRuntime(t, layout, unusableRuntime{mode: 0o777})
	path := filepath.Join(t.TempDir(), "state.json")
	err := ownedStateRegistry(t, path, "inst", layout)
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("registry with a 0000 live socket = %v, want the probe refusal", err)
	}
	assertNoIDWritten(t, path)
	if text := err.Error(); !strings.Contains(text, "cannot be checked") || !strings.Contains(text, "HERRSCHER_INSTANCE_ID") {
		t.Errorf("refusal = %q, want the probe failure and the HERRSCHER_INSTANCE_ID remedy", text)
	}
	assertRefusalNamesCause(t, err, unusableRuntime{mode: 0o777}.cause(layout))
}

func TestAFreshStateOnARuntimeDirOwnedByAnotherAccountIsRefusedWithTheUnsafeDirText(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root owns /")
	}
	layout, err := RuntimeAt("/")
	if err != nil {
		t.Fatal(err)
	}
	assertUnsafeRuntimeRefusal(t, layout, runtimedir.KindForeignOwner, map[i18n.Language]string{
		i18n.English: "another account created it",
		i18n.French:  "un autre compte l'a créé",
	})
}

func TestAFreshStateOnARuntimeDirThatIsAFileIsRefusedWithTheUnsafeDirText(t *testing.T) {
	file := filepath.Join(testRuntime(t).Dir(), "run")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	layout, err := RuntimeAt(file)
	if err != nil {
		t.Fatal(err)
	}
	assertUnsafeRuntimeRefusal(t, layout, runtimedir.KindNotDir, map[i18n.Language]string{
		i18n.English: "cannot be used: ",
		i18n.French:  "inutilisable : ",
	})
}

func assertUnsafeRuntimeRefusal(t *testing.T, layout RuntimeLayout, kind runtimedir.Kind, wants map[i18n.Language]string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	err := ownedStateRegistry(t, path, "inst", layout)
	if unsafe, isUnsafe := errors.AsType[*runtimedir.UnsafeError](err); !isUnsafe || unsafe.Kind != kind {
		t.Fatalf("registry on runtime dir %s = %v, want the %s refusal", layout.Dir(), err, kind)
	}
	assertNoIDWritten(t, path)
	for lang, want := range wants {
		if text := NewMessages().Localize(clitext.NewMessages(), lang, err).Error(); !strings.Contains(text, want) || !strings.Contains(text, layout.Dir()) || kind == runtimedir.KindNotDir && !strings.Contains(text, "is not a directory") {
			t.Errorf("%s text = %q, want %q naming %s", lang, text, want, layout.Dir())
		}
	}
}

func TestARegistryThatOwnsAFreshStateWritesNoIDWhileAnotherProcessHoldsTheLockOfAnOpenAccessRuntimeDir(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	layout := testRuntime(t)
	release, err := lockInstance(newHostMessages(), layout, "inst")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	chmodRuntime(t, layout, unusableRuntime{mode: 0o755})
	if err := ownedStateRegistry(t, path, "inst", layout); !errors.Is(err, errInstanceLocked) {
		t.Fatalf("registry over a fresh state while the lock of that id is held = %v, want the instance refused as locked", err)
	}
	assertNoIDWritten(t, path)
}
