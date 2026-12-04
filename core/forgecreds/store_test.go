package forgecreds

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/vault"
)

func mustHost(t *testing.T, name string) contracts.ForgeHost {
	t.Helper()
	host, err := contracts.ParseForgeHost(name)
	if err != nil {
		t.Fatalf("ParseForgeHost(%q): %v", name, err)
	}
	return host
}

func writeRawRecord(t *testing.T, dir string, host contracts.ForgeHost, raw string) {
	t.Helper()
	opened, err := vault.OpenForWrite(dir)
	if err != nil {
		t.Fatalf("OpenForWrite: %v", err)
	}
	if err := opened.Set(entryName(host.String()), entryKind, raw); err != nil {
		t.Fatalf("Set raw record: %v", err)
	}
}

func walkFiles(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	files := make(map[string][]byte)
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		data, readErr := os.ReadFile(filepath.Clean(path))
		if readErr != nil {
			return readErr
		}
		files[path] = data
		return nil
	})
	if err != nil {
		t.Fatalf("walk state directory: %v", err)
	}
	return files
}

func TestSavedRecordLivesInTheVaultNeverInPlaintext(t *testing.T) {
	dir := t.TempDir()
	const token = "ghu_PLAINTEXT_SENTINEL_91f2"
	if err := NewStore(dir).Put(t.Context(), mustHost(t, "github.com"), Record{AccessToken: token, RefreshToken: "ghr_PLAINTEXT_SENTINEL_91f2"}); err != nil {
		t.Fatalf("Put: %v", err)
	}
	for path, data := range walkFiles(t, dir) {
		if strings.Contains(string(data), "PLAINTEXT_SENTINEL") {
			t.Fatalf("%s holds the forge token in plain text", path)
		}
	}
	if _, err := os.Stat(NewStore(dir).Path()); err != nil {
		t.Fatalf("the vault file is missing after Put: %v", err)
	}
}

func TestSavedRecordFileIsReadableByItsOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes carry no owner-only meaning on windows")
	}
	store := NewStore(t.TempDir())
	if err := store.Put(t.Context(), mustHost(t, "github.com"), Record{AccessToken: "ghu_secret"}); err != nil {
		t.Fatalf("Put: %v", err)
	}
	info, err := os.Stat(store.Path())
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("vault file mode = %o, want 600", mode)
	}
}

func TestSavedRecordSurvivesAReopenedStore(t *testing.T) {
	dir := t.TempDir()
	host := mustHost(t, "github.com")
	if err := NewStore(dir).Put(t.Context(), host, Record{AccessToken: "ghu_secret", Login: "octo"}); err != nil {
		t.Fatalf("Put: %v", err)
	}
	record, found, err := NewStore(dir).Get(t.Context(), host)
	if err != nil || !found {
		t.Fatalf("Get after reopening = found %v, err %v", found, err)
	}
	if record.AccessToken != "ghu_secret" || record.Login != "octo" {
		t.Fatalf("Get after reopening = %+v, want the saved record", record)
	}
}

func TestHostsListsEverySavedRecord(t *testing.T) {
	store := NewStore(t.TempDir())
	for _, name := range []string{"github.com", "ghe.example.com:8443"} {
		if err := store.Put(t.Context(), mustHost(t, name), Record{AccessToken: "ghu_" + name}); err != nil {
			t.Fatalf("Put %s: %v", name, err)
		}
	}
	hosts, err := store.Hosts(t.Context())
	if err != nil {
		t.Fatalf("Hosts: %v", err)
	}
	if len(hosts) != 2 {
		t.Fatalf("Hosts = %v, want both saved hosts", hosts)
	}
}

func TestDeleteReportsWhetherARecordExisted(t *testing.T) {
	store := NewStore(t.TempDir())
	host := mustHost(t, "github.com")
	if removed, err := store.Delete(t.Context(), host); err != nil || removed {
		t.Fatalf("Delete with no record = %v, %v; want false, nil", removed, err)
	}
	if err := store.Put(t.Context(), host, Record{AccessToken: "ghu_secret"}); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if removed, err := store.Delete(t.Context(), host); err != nil || !removed {
		t.Fatalf("Delete of a saved record = %v, %v; want true, nil", removed, err)
	}
	if _, found, err := store.Get(t.Context(), host); err != nil || found {
		t.Fatalf("Get after Delete = found %v, err %v; want no record", found, err)
	}
}

func TestDeleteRemovesACorruptRecord(t *testing.T) {
	dir := t.TempDir()
	host := mustHost(t, "github.com")
	writeRawRecord(t, dir, host, `{"host": "github.com", "access_token": "ghu_LEFT_BEHIND"`)
	store := NewStore(dir)
	removed, err := store.Delete(t.Context(), host)
	if err != nil || !removed {
		t.Fatalf("Delete of a corrupt record = %v, %v; want true, nil", removed, err)
	}
	if _, found, err := store.Get(t.Context(), host); err != nil || found {
		t.Fatalf("Get after deleting the corrupt record = found %v, err %v; want no record", found, err)
	}
}

func TestCorruptRecordIsRefusedWithoutEchoingItsContent(t *testing.T) {
	dir := t.TempDir()
	host := mustHost(t, "github.com")
	const leaked = "ghu_CORRUPT_SECRET"
	writeRawRecord(t, dir, host, `{"host": `+leaked)
	_, _, err := NewStore(dir).Get(t.Context(), host)
	if !errors.Is(err, ErrStoreCorrupt) {
		t.Fatalf("Get on a corrupt record = %v, want ErrStoreCorrupt", err)
	}
	if strings.Contains(err.Error(), leaked) {
		t.Fatalf("the error %q carries the record content", err)
	}
}

func TestLegacyPlaintextFileIsRefusedAndNeverRead(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, legacyFileName)
	if err := os.WriteFile(legacy, []byte(`{"hosts": {"github.com": {"access_token": "ghu_OLD"}}}`), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	err := CheckLegacy(dir)
	if !errors.Is(err, ErrLegacyFile) {
		t.Fatalf("CheckLegacy with a plaintext file = %v, want ErrLegacyFile", err)
	}
	legacyErr, _ := errors.AsType[LegacyFileError](err)
	if legacyErr.Path != legacy {
		t.Fatalf("LegacyFileError names %q, want %q", legacyErr.Path, legacy)
	}
	if _, found, getErr := NewStore(dir).Get(t.Context(), mustHost(t, "github.com")); getErr != nil || found {
		t.Fatalf("the plaintext file was migrated: found %v, err %v", found, getErr)
	}
}

func TestCheckLegacyAcceptsAStateDirectoryWithoutTheFile(t *testing.T) {
	if err := CheckLegacy(t.TempDir()); err != nil {
		t.Fatalf("CheckLegacy on a clean directory = %v", err)
	}
}

func TestRecordExpiryFollowsTheRefreshTokenWhenThereIsOne(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	withRefresh := Record{
		AccessToken:      "ghu",
		RefreshToken:     "ghr",
		AccessExpiresAt:  now.Add(-time.Hour),
		RefreshExpiresAt: now.Add(time.Hour),
	}
	if withRefresh.Expired(now) {
		t.Fatalf("a record whose refresh token is valid reports expired")
	}
	withRefresh.RefreshExpiresAt = now.Add(-time.Minute)
	if !withRefresh.Expired(now) {
		t.Fatalf("a record whose refresh token ran out does not report expired")
	}
	withoutRefresh := Record{AccessToken: "ghu", AccessExpiresAt: now.Add(-time.Minute)}
	if !withoutRefresh.Expired(now) {
		t.Fatalf("a record without refresh token whose access token ran out does not report expired")
	}
}

func TestRenewSoonWarnsInsideTheWindowOnly(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	record := Record{RefreshToken: "ghr", RefreshExpiresAt: now.Add(10 * 24 * time.Hour)}
	if !record.RenewSoon(now) {
		t.Fatalf("a refresh token that runs out in 10 days does not warn")
	}
	record.RefreshExpiresAt = now.Add(30 * 24 * time.Hour)
	if record.RenewSoon(now) {
		t.Fatalf("a refresh token that runs out in 30 days warns")
	}
}
