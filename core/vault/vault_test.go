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
)

const sentinel = "sk-sentinel-7f3a91c2-do-not-print"

func openWritable(t *testing.T) (*Vault, string) {
	t.Helper()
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
