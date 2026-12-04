package vault

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

const sentinel = "sk-sentinel-7f3a91c2-do-not-print"

func keyringUp(t *testing.T) {
	t.Helper()
	keyring.MockInit()
}

func keyringDown(t *testing.T) {
	t.Helper()
	keyring.MockInitWithError(errors.New("no secret service in this test"))
}

func openWritable(t *testing.T) (*Vault, string) {
	t.Helper()
	keyringDown(t)
	dir := t.TempDir()
	v, err := OpenForWrite(dir)
	if err != nil {
		t.Fatal(err)
	}
	return v, dir
}

func TestSetThenValueRoundTrips(t *testing.T) {
	v, dir := openWritable(t)
	if err := v.Set("anthropic-main", "api_key", sentinel); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.Value("anthropic-main")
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
	if _, err := Open(copied); !errors.Is(err, ErrKeyAbsent) {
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
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.Value("first"); !errors.Is(err, ErrLocked) {
		t.Fatalf("Value of a swapped entry: %v, want ErrLocked", err)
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
	if _, err := Open(dir); !errors.Is(err, ErrUnknownVersion) {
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
	if _, err := Open(dir); !errors.Is(err, ErrKeyFileOpen) {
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
	if err := v.Rotate(); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(oldKey, v.key) {
		t.Fatal("Rotate kept the key")
	}
	reopened, err := Open(dir)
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
	v, err := OpenForWrite(dir)
	if err != nil {
		t.Fatal(err)
	}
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
	reopened, err := Open(dir)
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
	v, err := OpenForWrite(dir)
	if err != nil {
		t.Fatal(err)
	}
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
	v, err := OpenForWrite(dir)
	if err != nil {
		t.Fatal(err)
	}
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
	if err := keyring.Delete(keyringService, v.Home().Account); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenForWrite(dir); !errors.Is(err, ErrKeyAbsent) {
		t.Fatalf("OpenForWrite without its key: %v, want ErrKeyAbsent", err)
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
	v, err := OpenForWrite(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, keyFileName)); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenForWrite(dir); !errors.Is(err, ErrKeyAbsent) {
		t.Fatalf("OpenForWrite without the key file: %v, want ErrKeyAbsent", err)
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
			v, err := OpenForWrite(dir)
			if err != nil {
				t.Fatal(err)
			}
			if err := v.Set("forge", "token", sentinel); err != nil {
				t.Fatal(err)
			}
			fresh, err := newKey()
			if err != nil {
				t.Fatal(err)
			}
			next, err := v.resealed(fresh)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := v.keys.pending().store(fresh); err != nil {
				t.Fatal(err)
			}
			if err := v.writeFile(next); err != nil {
				t.Fatal(err)
			}
			reopened, err := Open(dir)
			if err != nil {
				t.Fatalf("Open after a rotation stopped before the key swap: %v", err)
			}
			got, err := reopened.Value("forge")
			if err != nil || got != sentinel {
				t.Fatalf("Value after interrupted rotation = %q, %v", got, err)
			}
			if _, _, err := v.keys.pending().load(); !errors.Is(err, ErrKeyAbsent) {
				t.Fatalf("pending key not finalized: %v", err)
			}
		})
	}
}

func TestRotateKeepsRecoverableBackups(t *testing.T) {
	keyringDown(t)
	v, dir := openWritable(t)
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	oldKey := append([]byte(nil), v.key...)
	if err := v.Rotate(); err != nil {
		t.Fatal(err)
	}
	backup, err := readFile(filepath.Join(dir, fileName+backupSuffix))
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

func TestRotateWithKeyringWritesNoKeyBackupFile(t *testing.T) {
	keyringUp(t)
	dir := t.TempDir()
	v, err := OpenForWrite(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	if err := v.Rotate(); err != nil {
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
			reopened, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := reopened.Value("forge"); !errors.Is(err, ErrLocked) {
				t.Fatalf("Value after editing %s: %v, want ErrLocked", name, err)
			}
		})
	}
}
