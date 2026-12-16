package vault

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher/internal/filelock"
)

const sentinel = "sk-sentinel-7f3a91c2-do-not-print"

func holdVaultLock(ctx context.Context, t *testing.T, dir string, take func(context.Context, *os.Root, string) (func(), error)) func() {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	release, err := take(ctx, root, lockFileName)
	if err != nil {
		t.Fatal(err)
	}
	return release
}

func keyringUp(t *testing.T) {
	t.Helper()
	keyring.MockInit()
}

func keyringDown(t *testing.T) {
	t.Helper()
	keyring.MockInitWithError(errors.New("no secret service in this test"))
}

func openWritable(t *testing.T) (*Editor, string) {
	t.Helper()
	keyringDown(t)
	dir := t.TempDir()
	return openWritableAt(t, dir), dir
}

func openWritableAt(t *testing.T, dir string) *Editor {
	t.Helper()
	opened, err := openVault(t.Context(), rootAt(t, dir), true, osRing())
	if err != nil {
		t.Fatal(err)
	}
	return opened
}

func createWritable(ctx context.Context, dir string) error {
	return Edit(ctx, dir, true, func(*Editor) error { return nil })
}

func TestSetThenValueRoundTrips(t *testing.T) {
	v, dir := openWritable(t)
	if err := v.Set("arbor-main", "api_key", sentinel); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.Value("arbor-main")
	if err != nil {
		t.Fatal(err)
	}
	if got != sentinel {
		t.Fatalf("Value = %q, want the stored secret", got)
	}
}

func TestVaultFileHoldsNoPlaintext(t *testing.T) {
	v, dir := openWritable(t)
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(sentinel)) {
		t.Fatal("vault file holds the secret in clear")
	}
}

func TestCopyWithoutKeyYieldsNothing(t *testing.T) {
	v, dir := openWritable(t)
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	copied := t.TempDir()
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(copied, fileName), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(t.Context(), copied); !errors.Is(err, ErrKeyAbsent) {
		t.Fatalf("Open without key: %v, want ErrKeyAbsent", err)
	}
}

func TestSwappedCiphertextFailsBecauseNameIsAuthenticated(t *testing.T) {
	v, dir := openWritable(t)
	if err := v.Set("first", "token", "value-one-123456"); err != nil {
		t.Fatal(err)
	}
	if err := v.Set("second", "token", "value-two-123456"); err != nil {
		t.Fatal(err)
	}
	swapped := v.file.clone()
	swapped.Entries["first"], swapped.Entries["second"] = swapped.Entries["second"], swapped.Entries["first"]
	if err := v.writeFile(swapped); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(t.Context(), dir); !errors.Is(err, ErrLocked) {
		t.Fatalf("Open of swapped entries: %v, want ErrLocked", err)
	}
}

func TestEachWriteUsesAFreshNonce(t *testing.T) {
	v, _ := openWritable(t)
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	first := v.file.Entries["forge"].Nonce
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(first, v.file.Entries["forge"].Nonce) {
		t.Fatal("two writes of one entry reused a nonce")
	}
}

func TestUnknownVersionIsRefusedWithTypedError(t *testing.T) {
	v, dir := openWritable(t)
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	future := v.file.clone()
	future.Version = FormatVersion + 1
	if err := v.writeFile(future); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(t.Context(), dir); !errors.Is(err, ErrUnknownVersion) {
		t.Fatalf("Open of a future version: %v, want ErrUnknownVersion", err)
	}
}

func TestKeyFileReadableByOthersIsRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission bits are not enforced on windows")
	}
	_, dir := openWritable(t)
	if err := os.Chmod(filepath.Join(dir, keyFileName), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(t.Context(), dir); !errors.Is(err, ErrKeyFileOpen) {
		t.Fatalf("Open with a 0644 key: %v, want ErrKeyFileOpen", err)
	}
}

func TestFilesAreWrittenOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission bits are not enforced on windows")
	}
	v, dir := openWritable(t)
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{fileName, keyFileName} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("%s mode = %v, want 0600", name, info.Mode().Perm())
		}
	}
}

func TestListCarriesNamesAndTypesNeverValues(t *testing.T) {
	v, _ := openWritable(t)
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	infos := v.List()
	if len(infos) != 1 || infos[0].Name != "forge" || infos[0].Type != "token" {
		t.Fatalf("List = %+v, want one forge token entry", infos)
	}
	if strings.Contains(fmt.Sprintf("%+v %#v", infos, infos), sentinel) {
		t.Fatal("List output holds a secret value")
	}
}

func TestRotateReencryptsEveryEntry(t *testing.T) {
	v, dir := openWritable(t)
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	oldKey := append([]byte(nil), v.key...)
	if err := v.Rotate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(oldKey, v.key) {
		t.Fatal("Rotate kept the key")
	}
	reopened, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.Value("forge")
	if err != nil {
		t.Fatal(err)
	}
	if got != sentinel {
		t.Fatal("value lost across rotation")
	}
	if _, err := os.Stat(filepath.Join(dir, keyStaging)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("staged key left behind: %v", err)
	}
}

func TestRemoveDeletesEntry(t *testing.T) {
	v, _ := openWritable(t)
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	if err := v.Remove("forge"); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Value("forge"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Value after Remove: %v, want ErrNotFound", err)
	}
	if err := v.Remove("forge"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second Remove: %v, want ErrNotFound", err)
	}
}

func TestRefusesBlankValueAndBadName(t *testing.T) {
	v, _ := openWritable(t)
	if err := v.Set("forge", "token", "  \n"); !errors.Is(err, ErrEmptySecret) {
		t.Fatalf("blank value: %v, want ErrEmptySecret", err)
	}
	if err := v.Set("../escape", "token", sentinel); !errors.Is(err, ErrBadName) {
		t.Fatalf("bad name: %v, want ErrBadName", err)
	}
}

func TestKeyLivesInTheKeyringWhenItAnswers(t *testing.T) {
	keyringUp(t)
	dir := t.TempDir()
	v := openWritableAt(t, dir)
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	if !v.Home().Keyring {
		t.Fatalf("Home = %+v, want the keyring", v.Home())
	}
	if _, err := os.Stat(filepath.Join(dir, keyFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("key file written beside a working keyring: %v", err)
	}
	stored, err := keyring.Get(keyringService, v.Home().Account)
	if err != nil || stored == "" {
		t.Fatalf("keyring holds no key under the state account: %v", err)
	}
	reopened, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := reopened.Value("forge"); err != nil || got != sentinel {
		t.Fatalf("Value from the keyring key = %q, %v", got, err)
	}
}

func TestKeyFallsBackToTheKeyFileWhenKeyringIsDown(t *testing.T) {
	keyringDown(t)
	dir := t.TempDir()
	v := openWritableAt(t, dir)
	if v.Home().Keyring || v.Home().Path != filepath.Join(dir, keyFileName) {
		t.Fatalf("Home = %+v, want the key file beside the vault", v.Home())
	}
	if _, err := os.Stat(filepath.Join(dir, keyFileName)); err != nil {
		t.Fatalf("no key file written on fallback: %v", err)
	}
}

func TestMissingKeyOfAVaultWithEntriesIsNeverRegenerated(t *testing.T) {
	keyringUp(t)
	dir := t.TempDir()
	v := openWritableAt(t, dir)
	if err := v.Set("first", "token", "value-one-123456"); err != nil {
		t.Fatal(err)
	}
	if err := v.Set("second", "token", "value-two-123456"); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if err = keyring.Delete(keyringService, v.Home().Account); err != nil {
		t.Fatal(err)
	}
	if err = createWritable(t.Context(), dir); !errors.Is(err, ErrKeyAbsent) {
		t.Fatalf("vault without its key: %v, want ErrKeyAbsent", err)
	}
	after, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("vault file changed while its key was missing")
	}
	if _, err := keyring.Get(keyringService, v.Home().Account); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("a new key was stored for a vault with entries: %v", err)
	}
}

func TestMissingKeyOfAVaultWithEntriesLeavesNoKeyFileInFallback(t *testing.T) {
	keyringDown(t)
	dir := t.TempDir()
	v := openWritableAt(t, dir)
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, keyFileName)); err != nil {
		t.Fatal(err)
	}
	if err := createWritable(t.Context(), dir); !errors.Is(err, ErrKeyAbsent) {
		t.Fatalf("vault without the key file: %v, want ErrKeyAbsent", err)
	}
	if _, err := os.Stat(filepath.Join(dir, keyFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a key file was regenerated for a vault with entries: %v", err)
	}
}

func TestInterruptedRotationStillOpensEveryEntry(t *testing.T) {
	for _, mode := range []struct {
		name string
		up   func(*testing.T)
	}{{"keyring", keyringUp}, {"key file", keyringDown}} {
		t.Run(mode.name, func(t *testing.T) {
			mode.up(t)
			dir := t.TempDir()
			v := openWritableAt(t, dir)
			if err := v.Set("forge", "token", sentinel); err != nil {
				t.Fatal(err)
			}
			stageRotationWithoutSwap(t, v)
			checkRotationStillOpens(t, dir, v)
		})
	}
}

func stageRotationWithoutSwap(t *testing.T, v *Editor) {
	t.Helper()
	fresh, err := newKey()
	if err != nil {
		t.Fatal(err)
	}
	next, err := v.resealed(fresh)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.keys.pending().store(context.Background(), fresh); err != nil {
		t.Fatal(err)
	}
	if err := v.writeFile(next); err != nil {
		t.Fatal(err)
	}
}

func checkRotationStillOpens(t *testing.T, dir string, v *Editor) {
	t.Helper()
	reopened, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatalf("Open after a rotation stopped before the key swap: %v", err)
	}
	got, err := reopened.Value("forge")
	if err != nil || got != sentinel {
		t.Fatalf("Value after interrupted rotation = %q, %v", got, err)
	}
	if _, err := v.keys.pending().candidates(context.Background()); err != nil {
		t.Fatalf("a read dropped the pending key: %v", err)
	}
	if err := Edit(t.Context(), dir, false, func(*Editor) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := v.keys.pending().candidates(context.Background()); !errors.Is(err, ErrKeyAbsent) {
		t.Fatalf("pending key not finalized by a write: %v", err)
	}
}

func TestRotateKeepsRecoverableBackups(t *testing.T) {
	keyringDown(t)
	v, dir := openWritable(t)
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	oldKey := append([]byte(nil), v.key...)
	if err := v.Rotate(t.Context()); err != nil {
		t.Fatal(err)
	}
	backup, err := readFile(rootAt(t, dir), fileName+backupSuffix)
	if err != nil {
		t.Fatalf("vault backup: %v", err)
	}
	plain, err := openEntry(oldKey, "forge", backup.Entries["forge"])
	if err != nil || string(plain) != sentinel {
		t.Fatalf("backup vault does not open with the old key: %v", err)
	}
	backedKey, err := os.ReadFile(filepath.Join(dir, keyFileName+backupSuffix))
	if err != nil {
		t.Fatalf("key backup: %v", err)
	}
	if !bytes.Equal(backedKey, oldKey) {
		t.Fatal("key backup holds a different key than the one rotated away")
	}
}

func TestEditSweepsStagingResiduesAndKeepsRotationBackups(t *testing.T) {
	keyringDown(t)
	dir := t.TempDir()
	v := openWritableAt(t, dir)
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	if err := v.Rotate(t.Context()); err != nil {
		t.Fatal(err)
	}
	backups := []string{fileName + backupSuffix, keyFileName + backupSuffix}
	kept := append([]string{fileName, keyFileName}, backups...)
	orphans := []string{".vault.json.4001", ".vault.json.bak.4002", ".vault.key.4003", ".vault.key.bak.4004", ".vault.key.new.4005"}
	const live = ".vault.json.4006"
	placeAgedResidues(t, dir, orphans)
	ageFiles(t, dir, backups)
	placeFile(t, dir, live, "writer in progress")
	if err := Edit(t.Context(), dir, true, func(*Editor) error { return nil }); err != nil {
		t.Fatal(err)
	}
	assertAbsent(t, dir, orphans)
	assertPresent(t, dir, append(kept, live))
}

func placeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), fileMode); err != nil {
		t.Fatal(err)
	}
}

func ageFiles(t *testing.T, dir string, names []string) {
	t.Helper()
	old := time.Now().Add(-time.Hour)
	for _, name := range names {
		if err := os.Chtimes(filepath.Join(dir, name), old, old); err != nil {
			t.Fatal(err)
		}
	}
}

func placeAgedResidues(t *testing.T, dir string, names []string) {
	t.Helper()
	for _, name := range names {
		placeFile(t, dir, name, "residue")
	}
	ageFiles(t, dir, names)
}

func assertAbsent(t *testing.T, dir string, names []string) {
	t.Helper()
	for _, name := range names {
		if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("staging residue %s survived the sweep: %v", name, err)
		}
	}
}

func assertPresent(t *testing.T, dir string, names []string) {
	t.Helper()
	for _, name := range names {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("sweep removed %s, which a write or a rotation keeps: %v", name, err)
		}
	}
}

func TestRotateWithKeyringWritesNoKeyBackupFile(t *testing.T) {
	keyringUp(t)
	dir := t.TempDir()
	v := openWritableAt(t, dir)
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	if err := v.Rotate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, keyFileName+backupSuffix)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("key backup written to disk while the keyring holds the key: %v", err)
	}
}

func TestTypeAndUpdateTimeAreAuthenticated(t *testing.T) {
	mutations := map[string]func(*entry){
		"type":       func(stored *entry) { stored.Type = "password" },
		"updated_at": func(stored *entry) { stored.UpdatedAt = stored.UpdatedAt.Add(time.Hour) },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			v, dir := openWritable(t)
			if err := v.Set("forge", "token", sentinel); err != nil {
				t.Fatal(err)
			}
			tampered := v.file.clone()
			stored := tampered.Entries["forge"]
			mutate(&stored)
			tampered.Entries["forge"] = stored
			if err := v.writeFile(tampered); err != nil {
				t.Fatal(err)
			}
			if _, err := Open(t.Context(), dir); !errors.Is(err, ErrLocked) {
				t.Fatalf("Open after editing %s: %v, want ErrLocked", name, err)
			}
		})
	}
}

type stubbornRing struct {
	stallGet bool
	stallSet bool
	release  chan struct{}
	unblocks sync.Once
	gets     atomic.Int32
	sets     atomic.Int32
	deletes  atomic.Int32
}

func (r *stubbornRing) unblock() {
	r.unblocks.Do(func() { close(r.release) })
}

func (r *stubbornRing) Get(_, _ string) (string, error) {
	r.gets.Add(1)
	if r.stallGet {
		<-r.release
	}
	return "", keyring.ErrNotFound
}

func (r *stubbornRing) Set(_, _, _ string) error {
	r.sets.Add(1)
	if r.stallSet {
		<-r.release
	}
	return nil
}

func (r *stubbornRing) Delete(_, _ string) error {
	r.deletes.Add(1)
	return keyring.ErrNotFound
}

func silentRing(t *testing.T, ring *stubbornRing) *ringGate {
	t.Helper()
	ring.release = make(chan struct{})
	t.Cleanup(ring.unblock)
	return &ringGate{backend: ring, wait: 20 * time.Millisecond}
}

func TestKeyringThatNeverAnswersFallsBackToTheKeyFile(t *testing.T) {
	ring := &stubbornRing{stallGet: true}
	dir := t.TempDir()
	v, err := openVault(context.Background(), rootAt(t, dir), true, silentRing(t, ring))
	if err != nil {
		t.Fatalf("Edit with a silent keyring: %v", err)
	}
	if v.Home().Keyring || !errors.Is(v.Home().Fallback, ErrKeyringTimeout) {
		t.Fatalf("Home = %+v, want the key file with a keyring timeout as its reason", v.Home())
	}
	if _, err := os.Stat(filepath.Join(dir, keyFileName)); err != nil {
		t.Fatalf("no key file written on the timeout fallback: %v", err)
	}
	if got := ring.sets.Load(); got != 0 {
		t.Fatalf("keyring Set attempted %d times after its Get timed out in the same operation", got)
	}
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	if got, err := v.Value("forge"); err != nil || got != sentinel {
		t.Fatalf("Value through the key file = %q, %v", got, err)
	}
}

func TestSetThatTimesOutWritesNothingMoreToTheKeyring(t *testing.T) {
	ring := &stubbornRing{stallSet: true}
	dir := t.TempDir()
	v, err := openVault(context.Background(), rootAt(t, dir), true, silentRing(t, ring))
	if err != nil {
		t.Fatalf("Edit with a Set that never returns: %v", err)
	}
	if !errors.Is(v.Home().Fallback, ErrKeyringTimeout) {
		t.Fatalf("Home = %+v, want the keyring timeout as the fallback reason", v.Home())
	}
	if got := ring.deletes.Load(); got != 0 {
		t.Fatalf("keyring Delete attempted %d times after a Set timed out in the same operation", got)
	}
	if err = v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatalf("Open after a timed out Set: %v", err)
	}
	if got, err := reopened.Value("forge"); err != nil || got != sentinel {
		t.Fatalf("Value after a timed out Set = %q, %v", got, err)
	}
}

func TestStaleKeyringKeyDoesNotWinOverTheKeyFile(t *testing.T) {
	keyringUp(t)
	dir := t.TempDir()
	v := openWritableAt(t, dir)
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	right, err := newKey()
	if err != nil {
		t.Fatal(err)
	}
	if err = keyring.Set(keyringService, v.Home().Account, base64.StdEncoding.EncodeToString(right)); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, keyFileName), v.key, fileMode); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatalf("Open with a stale keyring key beside the right key file: %v", err)
	}
	if got, err := reopened.Value("forge"); err != nil || got != sentinel {
		t.Fatalf("Value = %q, %v", got, err)
	}
}

func TestAbsentKeyNamesTheKeyringAccountItWasExpectedIn(t *testing.T) {
	keyringUp(t)
	dir := t.TempDir()
	v := openWritableAt(t, dir)
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	account := v.Home().Account
	if err := keyring.Delete(keyringService, account); err != nil {
		t.Fatal(err)
	}
	_, err := Open(t.Context(), dir)
	var absent KeyAbsentError
	if !errors.Is(err, ErrKeyAbsent) || !errors.As(err, &absent) {
		t.Fatalf("Open without the keyring key: %v, want a KeyAbsentError", err)
	}
	if !absent.Home.Keyring || absent.Home.Account != account {
		t.Fatalf("expected home = %+v, want the keyring account %s", absent.Home, account)
	}
}

func TestAbsentKeyNamesTheKeyFileItWasExpectedIn(t *testing.T) {
	keyringDown(t)
	dir := t.TempDir()
	v := openWritableAt(t, dir)
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, keyFileName)); err != nil {
		t.Fatal(err)
	}
	_, err := Open(t.Context(), dir)
	var absent KeyAbsentError
	if !errors.Is(err, ErrKeyAbsent) || !errors.As(err, &absent) {
		t.Fatalf("Open without the key file: %v, want a KeyAbsentError", err)
	}
	if absent.Home.Keyring || absent.Home.Path != filepath.Join(dir, keyFileName) {
		t.Fatalf("expected home = %+v, want the key file beside the vault", absent.Home)
	}
}

func TestSymlinkedStateDirectoryKeepsItsKeyAccount(t *testing.T) {
	actual := t.TempDir()
	link := filepath.Join(t.TempDir(), "state-link")
	if err := os.Symlink(actual, link); err != nil {
		t.Skipf("symbolic links are not available here: %v", err)
	}
	ring := osRing()
	direct, err := newKeyStore(rootAt(t, actual), ring)
	if err != nil {
		t.Fatal(err)
	}
	through, err := newKeyStore(rootAt(t, link), ring)
	if err != nil {
		t.Fatal(err)
	}
	if through.account != direct.account {
		t.Fatalf("account through a symlink = %s, want %s", through.account, direct.account)
	}
}

func TestParallelSetAndRotateLoseNoEntry(t *testing.T) {
	keyringUp(t)
	dir := t.TempDir()
	if err := Edit(context.Background(), dir, true, func(v *Editor) error {
		return v.Set("seed", "token", sentinel)
	}); err != nil {
		t.Fatal(err)
	}
	const writes = 8
	var group sync.WaitGroup
	errs := make(chan error, 2*writes)
	group.Add(2)
	go setEntries(&group, errs, dir, writes)
	go rotateRepeatedly(&group, errs, dir, writes)
	group.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("parallel write: %v", err)
		}
	}
	checkEveryEntryOpens(t, dir, writes)
}

func setEntries(group *sync.WaitGroup, errs chan<- error, dir string, writes int) {
	defer group.Done()
	for index := range writes {
		name := fmt.Sprintf("entry-%d", index)
		errs <- Edit(context.Background(), dir, true, func(v *Editor) error {
			return v.Set(name, "token", fmt.Sprintf("value-%d-123456", index))
		})
	}
}

func rotateRepeatedly(group *sync.WaitGroup, errs chan<- error, dir string, writes int) {
	defer group.Done()
	for range writes {
		errs <- Edit(context.Background(), dir, false, func(v *Editor) error {
			return v.Rotate(context.Background())
		})
	}
}

func checkEveryEntryOpens(t *testing.T, dir string, writes int) {
	t.Helper()
	reopened, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatalf("Open after parallel writes: %v", err)
	}
	if got := len(reopened.List()); got != writes+1 {
		t.Fatalf("entries after parallel writes = %d, want %d", got, writes+1)
	}
	for index := range writes {
		name := fmt.Sprintf("entry-%d", index)
		if got, err := reopened.Value(name); err != nil || got != fmt.Sprintf("value-%d-123456", index) {
			t.Fatalf("Value(%s) = %q, %v", name, got, err)
		}
	}
	if got, err := reopened.Value("seed"); err != nil || got != sentinel {
		t.Fatalf("Value(seed) = %q, %v", got, err)
	}
}

func TestOpenRefusesAKeyFileThatOpensNoEntry(t *testing.T) {
	v, dir := openWritable(t)
	if err := v.Set("arbor-main", "api_key", sentinel); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, keyFileName), bytes.Repeat([]byte{7}, keyBytes), fileMode); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(t.Context(), dir); !errors.Is(err, ErrLocked) {
		t.Fatalf("Open with a key that opens no entry: %v, want ErrLocked", err)
	}
}

func TestListOfAFreshVaultIsEmpty(t *testing.T) {
	keyringDown(t)
	opened, err := Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatalf("Open of a fresh vault: %v", err)
	}
	if infos := opened.List(); len(infos) != 0 {
		t.Fatalf("List of a fresh vault = %v, want no entry", infos)
	}
}

func TestRemoveOnAFreshVaultIsNotFound(t *testing.T) {
	keyringDown(t)
	err := Edit(t.Context(), t.TempDir(), false, func(opened *Editor) error {
		return opened.Remove("x")
	})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Remove on a fresh vault: %v, want ErrNotFound", err)
	}
}

func TestRotateOnAFreshVaultRefusesWithoutMentioningTheKey(t *testing.T) {
	keyringDown(t)
	err := Edit(t.Context(), t.TempDir(), false, func(opened *Editor) error {
		return opened.Rotate(t.Context())
	})
	if !errors.Is(err, ErrNothingToRotate) {
		t.Fatalf("Rotate on a fresh vault: %v, want ErrNothingToRotate", err)
	}
	if errors.Is(err, ErrKeyAbsent) {
		t.Fatalf("Rotate on a fresh vault blames a missing key: %v", err)
	}
}

func TestRefusesANameThatStartsWithADash(t *testing.T) {
	v, _ := openWritable(t)
	if err := v.Set("-x", "token", sentinel); !errors.Is(err, ErrBadName) {
		t.Fatalf("Set of the name -x: %v, want ErrBadName", err)
	}
}

func TestAnUnreadableStagedKeyIsReported(t *testing.T) {
	v, dir := openWritable(t)
	if err := v.Set("arbor-main", "api_key", sentinel); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, keyStaging), []byte("short"), fileMode); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(t.Context(), dir); !errors.Is(err, ErrKeyLength) {
		t.Fatalf("Open with an unreadable staged key: %v, want ErrKeyLength", err)
	}
}

func TestAStalledKeyringIsNotCalledAgainUntilItReturns(t *testing.T) {
	ring := &stubbornRing{stallGet: true}
	gate := silentRing(t, ring)
	if _, err := gate.get(context.Background(), "vault-test"); !errors.Is(err, ErrKeyringTimeout) {
		t.Fatalf("first Get of a stalled keyring: %v, want ErrKeyringTimeout", err)
	}
	if _, err := gate.get(context.Background(), "vault-test"); !errors.Is(err, ErrKeyringTimeout) {
		t.Fatalf("second Get while the first is still blocked: %v, want ErrKeyringTimeout", err)
	}
	if got := ring.gets.Load(); got != 1 {
		t.Fatalf("keyring called %d times while blocked, want 1", got)
	}
	ring.unblock()
	deadline := time.Now().Add(5 * time.Second)
	for {
		gate.mu.Lock()
		busy := gate.busy
		gate.mu.Unlock()
		if !busy {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the stalled keyring call never gave the gate back")
		}
		runtime.Gosched()
	}
	if _, err := gate.get(context.Background(), "vault-test"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("Get after the stalled call returned: %v, want keyring.ErrNotFound, the keyring is used again", err)
	}
	if got := ring.gets.Load(); got != 2 {
		t.Fatalf("keyring called %d times, want 2: once the stalled call returned it is asked again", got)
	}
}

func TestAKeyringReaderQueuedBehindAnotherGivesUpWhenItsContextEnds(t *testing.T) {
	ring := &stubbornRing{stallGet: true, release: make(chan struct{})}
	t.Cleanup(ring.unblock)
	gate := &ringGate{backend: ring, wait: time.Minute}
	first := make(chan error, 1)
	go func() {
		_, err := gate.get(context.Background(), "vault-test")
		first <- err
	}()
	deadline := time.Now().Add(5 * time.Second)
	for ring.gets.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the first reader never reached the keyring")
		}
		runtime.Gosched()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	second := make(chan error, 1)
	go func() {
		_, err := gate.get(ctx, "vault-test")
		second <- err
	}()
	select {
	case err := <-second:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("second reader: %v, want context.DeadlineExceeded", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second reader still queued on the keyring after its context ended")
	}
}

func TestAReadWithAnEndedContextSucceedsWhenTheKeyringIsFree(t *testing.T) {
	dir, ring := seededVault(t, "arbor-main")
	gate := &ringGate{backend: ring, wait: time.Second}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for range 100 {
		err := readWith(ctx, dir, gate, func(v *Vault) error {
			_, err := v.Value("arbor-main")
			return err
		})
		if err != nil {
			t.Fatalf("read with an ended context and a free keyring: %v, want success", err)
		}
	}
}

func TestAStalledKeyringCallEndsWhenItsContextEnds(t *testing.T) {
	ring := &stubbornRing{stallGet: true, release: make(chan struct{})}
	t.Cleanup(ring.unblock)
	gate := &ringGate{backend: ring, wait: time.Minute}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := gate.get(ctx, "vault-test")
		result <- err
	}()
	select {
	case err := <-result:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("get on a stalled keyring: %v, want context.DeadlineExceeded", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("get on a stalled keyring still waiting after its context ended")
	}
}

func TestAWaiterWhoseContextEndsLeavesNoTokenBehind(t *testing.T) {
	for iteration := range 5000 {
		assertNoTokenLeftBehind(t, iteration)
	}
}

func assertNoTokenLeftBehind(t *testing.T, iteration int) {
	t.Helper()
	ring := &stubbornRing{stallGet: true, release: make(chan struct{})}
	gate := &ringGate{backend: ring, wait: time.Second}
	holder := make(chan error, 1)
	go func() {
		_, err := gate.get(context.Background(), "vault-test")
		holder <- err
	}()
	deadline := time.Now().Add(5 * time.Second)
	for ring.gets.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("iteration %d: the holder never reached the keyring", iteration)
		}
		runtime.Gosched()
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	waiter := make(chan error, 1)
	go func() {
		_, err := gate.get(ctx, "vault-test")
		waiter <- err
	}()
	ring.unblock()
	select {
	case err := <-waiter:
		if !errors.Is(err, context.Canceled) && !errors.Is(err, keyring.ErrNotFound) {
			t.Fatalf("iteration %d: waiter: %v, want its context error or a served read", iteration, err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("iteration %d: the waiter whose context ended hung", iteration)
	}
	select {
	case err := <-holder:
		if !errors.Is(err, keyring.ErrNotFound) {
			t.Fatalf("iteration %d: holder: %v, want keyring.ErrNotFound", iteration, err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("iteration %d: the holder never gave the keyring back", iteration)
	}
	if _, err := gate.get(context.Background(), "vault-test"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("iteration %d: fresh reader: %v, want keyring.ErrNotFound: the waiter left its token behind", iteration, err)
	}
}

func TestAKeyInTheFileServesARead(t *testing.T) {
	v, dir := openWritable(t)
	if err := v.Set("arbor-main", "api_key", sentinel); err != nil {
		t.Fatal(err)
	}
	ring := &stubbornRing{stallGet: true, release: make(chan struct{})}
	t.Cleanup(ring.unblock)
	gate := &ringGate{backend: ring, wait: time.Minute}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	read := make(chan error, 1)
	go func() {
		read <- readWith(ctx, dir, gate, func(opened *Vault) error {
			got, err := opened.Value("arbor-main")
			if err != nil {
				return err
			}
			if got != sentinel {
				return fmt.Errorf("value %q, want the stored one", got)
			}
			return nil
		})
	}()
	select {
	case err := <-read:
		if err != nil {
			t.Fatalf("read whose keyring call ends with its context: %v, want the key file to serve it", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("read still waiting on the keyring after its context ended")
	}
}

func TestAKeyStoredWhileTheKeyringCallEndsFallsBackToTheFile(t *testing.T) {
	dir := t.TempDir()
	ring := &stubbornRing{stallSet: true, release: make(chan struct{})}
	t.Cleanup(ring.unblock)
	gate := &ringGate{backend: ring, wait: time.Minute}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	created := make(chan error, 1)
	go func() {
		v, err := openVault(ctx, rootAt(t, dir), true, gate)
		if err == nil && v.Home().Path == "" {
			err = errors.New("the new key stayed out of the key file")
		}
		created <- err
	}()
	select {
	case err := <-created:
		if err != nil {
			t.Fatalf("create whose keyring call ends with its context: %v, want the key file used", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("create still waiting on the keyring after its context ended")
	}
}

func TestAKeyStoredWithAnEndedContextGoesToAFreeKeyring(t *testing.T) {
	dir := t.TempDir()
	ring := &countingRing{secrets: make(map[string]string)}
	slot := keySlot{ring: &ringGate{backend: ring, wait: 5 * time.Second}, account: "vault-test", root: rootAt(t, dir), name: keyFileName, file: filepath.Join(dir, keyFileName)}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	home, err := slot.store(ctx, []byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatalf("store with an ended context on a free keyring: %v, want success", err)
	}
	if !home.Keyring || home.Fallback != nil {
		t.Fatalf("home = %+v, want the key in the keyring", home)
	}
	ring.mu.Lock()
	_, inKeyring := ring.secrets["vault-test"]
	ring.mu.Unlock()
	if !inKeyring {
		t.Fatal("the key is not in the keyring")
	}
	if _, err := os.Stat(slot.file); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("key file stat: %v, want no key file next to a keyring key", err)
	}
}

type hookedRing struct {
	*countingRing

	calls atomic.Int32
	hooks map[int32]func()
}

func (r *hookedRing) Set(service, account, secret string) error {
	err := r.countingRing.Set(service, account, secret)
	if hook := r.hooks[r.calls.Add(1)]; hook != nil {
		hook()
	}
	return err
}

func TestARotationEndsWhenItsContextEndsAfterTheFileIsRewritten(t *testing.T) {
	dir, ring := seededVault(t, "arbor-main")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	wrapped := &hookedRing{countingRing: ring, hooks: map[int32]func(){2: cancel}}
	v, err := openVault(ctx, rootAt(t, dir), false, &ringGate{backend: wrapped, wait: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err = v.Rotate(ctx); err != nil {
		t.Fatalf("rotation whose context ends after the file is rewritten: %v, want success", err)
	}
	if !v.Home().Keyring {
		t.Fatalf("home after the rotation %+v, want the keyring: the rotation fell back to the key file", v.Home())
	}
	reopened, err := openVault(context.Background(), rootAt(t, dir), false, &ringGate{backend: ring, wait: time.Second})
	if err != nil {
		t.Fatalf("reopen after the rotation: %v", err)
	}
	got, err := reopened.Value("arbor-main")
	if err != nil || got != "arbor-main-value" {
		t.Fatalf("value after the rotation: %q, %v", got, err)
	}
}

func TestARotationRemovesItsPendingKeyWhenItsContextEndsWhileTheSlotIsBusy(t *testing.T) {
	dir, ring := seededVault(t, "arbor-main")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var gate *ringGate
	holding := make(chan error, 1)
	queued := make(chan bool, 1)
	wrapped := &hookedRing{countingRing: ring, hooks: map[int32]func(){2: func() {
		cancel()
		go func() {
			err := gate.acquire(context.Background())
			if err == nil {
				time.AfterFunc(100*time.Millisecond, gate.release)
			}
			holding <- err
		}()
		queued <- awaitSlotWaiter(t.Name())
	}}}
	gate = &ringGate{backend: wrapped, wait: 5 * time.Second}
	v, err := openVault(ctx, rootAt(t, dir), false, gate)
	if err != nil {
		t.Fatal(err)
	}
	if err = v.Rotate(ctx); err != nil {
		t.Fatalf("rotation whose context ends while the slot is busy: %v, want success", err)
	}
	if !<-queued {
		t.Fatal("holder never queued for the slot before the swap released it")
	}
	if err = <-holding; err != nil {
		t.Fatalf("holder could not take the slot: %v", err)
	}
	pending, err := newKeyStore(rootAt(t, dir), nil)
	if err != nil {
		t.Fatal(err)
	}
	ring.mu.Lock()
	_, left := ring.secrets[pending.pending().account]
	ring.mu.Unlock()
	if left {
		t.Fatal("pending key left in the keyring after the rotation")
	}
}

func TestARotationKeepsTheKeyringWhenItsContextEndsWhileTheSwapWaitsForTheSlot(t *testing.T) {
	dir, ring := seededVault(t, "arbor-main")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var gate *ringGate
	holding := make(chan error, 1)
	queued := make(chan bool, 1)
	wrapped := &hookedRing{countingRing: ring, hooks: map[int32]func(){1: func() {
		go func() {
			err := gate.acquire(context.Background())
			if err == nil {
				cancel()
				time.AfterFunc(100*time.Millisecond, gate.release)
			}
			holding <- err
		}()
		queued <- awaitSlotWaiter(t.Name())
	}}}
	gate = &ringGate{backend: wrapped, wait: 5 * time.Second}
	v, err := openVault(ctx, rootAt(t, dir), false, gate)
	if err != nil {
		t.Fatal(err)
	}
	if err = v.Rotate(ctx); err != nil {
		t.Fatalf("rotation whose context ends while the swap waits for the slot: %v, want success", err)
	}
	if !<-queued {
		t.Fatal("holder never queued for the slot before the pending key was stored")
	}
	if err = <-holding; err != nil {
		t.Fatalf("holder could not take the slot: %v", err)
	}
	if !v.Home().Keyring {
		t.Fatalf("home after the rotation %+v, want the keyring: the swap fell back to the key file", v.Home())
	}
}

func awaitSlotWaiter(testName string) bool {
	deadline := time.Now().Add(5 * time.Second)
	for {
		if queuedForSlot(testName) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		runtime.Gosched()
	}
}

func queuedForSlot(testName string) bool {
	buf := make([]byte, 1<<22)
	stacks := string(buf[:runtime.Stack(buf, true)])
	for _, goroutine := range strings.Split(stacks, "\n\n") {
		if strings.Contains(goroutine, "created by") && strings.Contains(goroutine, testName) &&
			strings.Contains(goroutine, "ringGate).acquire") && strings.Contains(goroutine, "[select]") {
			return true
		}
	}
	return false
}

type fixedRing struct {
	account string
	secret  string
}

func (r fixedRing) Get(_, account string) (string, error) {
	if account != r.account {
		return "", keyring.ErrNotFound
	}
	return r.secret, nil
}

func (r fixedRing) Set(_, _, _ string) error { return nil }

func (r fixedRing) Delete(_, _ string) error { return nil }

func replaceKeyFileWithUnrelatedKey(t *testing.T, dir string) {
	t.Helper()
	unrelated, err := newKey()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, keyFileName), unrelated, fileMode); err != nil {
		t.Fatal(err)
	}
}

func TestLockedVaultNamesAKeyringThatDidNotAnswer(t *testing.T) {
	v, dir := openWritable(t)
	if err := v.Set("arbor-main", "api_key", sentinel); err != nil {
		t.Fatal(err)
	}
	replaceKeyFileWithUnrelatedKey(t, dir)
	_, err := openVault(context.Background(), rootAt(t, dir), false, silentRing(t, &stubbornRing{stallGet: true}))
	if !errors.Is(err, ErrLocked) || !errors.Is(err, ErrKeyringTimeout) {
		t.Fatalf("locked vault with a silent keyring: %v, want ErrLocked and ErrKeyringTimeout", err)
	}
	if !strings.Contains(err.Error(), ErrKeyringTimeout.Error()) {
		t.Fatalf("message %q does not say the keyring did not answer", err)
	}
}

func TestLockedVaultNamesAnUnreadableKeyringKey(t *testing.T) {
	v, dir := openWritable(t)
	if err := v.Set("arbor-main", "api_key", sentinel); err != nil {
		t.Fatal(err)
	}
	replaceKeyFileWithUnrelatedKey(t, dir)
	store, err := newKeyStore(rootAt(t, dir), nil)
	if err != nil {
		t.Fatal(err)
	}
	ring := &ringGate{backend: fixedRing{account: store.current().account, secret: "not base64 !!"}, wait: time.Second}
	_, err = openVault(context.Background(), rootAt(t, dir), false, ring)
	if !errors.Is(err, ErrLocked) || !errors.Is(err, ErrKeyEncoding) {
		t.Fatalf("locked vault with an unreadable keyring key: %v, want ErrLocked and ErrKeyEncoding", err)
	}
	if !strings.Contains(err.Error(), ErrKeyEncoding.Error()) {
		t.Fatalf("message %q does not say the keyring held an unreadable key", err)
	}
}

func shortenLockWait(t *testing.T) {
	t.Helper()
	saved := lockWait
	lockWait = 50 * time.Millisecond
	t.Cleanup(func() { lockWait = saved })
}

type openOutcome struct {
	vault *Vault
	err   error
}

func openWithinDeadline(t *testing.T, dir string) openOutcome {
	t.Helper()
	done := make(chan openOutcome, 1)
	go func() {
		opened, err := Open(t.Context(), dir)
		done <- openOutcome{opened, err}
	}()
	select {
	case got := <-done:
		return got
	case <-time.After(5 * time.Second):
		t.Fatal("Open did not return within 5 s while a write holds the lock")
		return openOutcome{}
	}
}

func TestOpenGivesUpOnAWriteThatHoldsTheLock(t *testing.T) {
	keyringDown(t)
	shortenLockWait(t)
	dir := t.TempDir()
	if err := createWritable(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	release := holdVaultLock(ctx, t, dir, filelock.AcquireIn)
	defer release()
	if got := openWithinDeadline(t, dir); !errors.Is(got.err, ErrWriteInProgress) {
		t.Fatalf("Open while a write holds the lock: %v, want ErrWriteInProgress", got.err)
	}
}

func TestEditGivesUpOnAWriteThatHoldsTheLock(t *testing.T) {
	keyringDown(t)
	shortenLockWait(t)
	dir := t.TempDir()
	if err := createWritable(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	release := holdVaultLock(ctx, t, dir, filelock.AcquireIn)
	defer release()
	ran := false
	err := Edit(ctx, dir, false, func(*Editor) error {
		ran = true
		return nil
	})
	if !errors.Is(err, ErrWriteInProgress) {
		t.Fatalf("Edit while a write holds the lock: %v, want ErrWriteInProgress", err)
	}
	if ran {
		t.Fatal("Edit ran its edit without the lock")
	}
}

func TestOpenDuringRotationNeverLosesTheKey(t *testing.T) {
	v, dir := openWritable(t)
	if err := v.Set("arbor-main", "api_key", sentinel); err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	failures := make(chan error, 64)
	group.Add(1)
	go func() {
		defer group.Done()
		for range 20 {
			if err := Edit(t.Context(), dir, false, func(opened *Editor) error { return opened.Rotate(context.Background()) }); err != nil {
				failures <- err
				return
			}
		}
	}()
	for range 50 {
		reopened, err := Open(t.Context(), dir)
		if err != nil {
			failures <- err
			break
		}
		got, err := reopened.Value("arbor-main")
		if err != nil {
			failures <- fmt.Errorf("value during rotation: %w", err)
			break
		}
		if got != sentinel {
			failures <- fmt.Errorf("value during rotation: %q", got)
			break
		}
	}
	group.Wait()
	close(failures)
	for err := range failures {
		t.Fatalf("open during rotation: %v", err)
	}
}
