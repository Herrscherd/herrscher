package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const knownLiteral = "KNOWN-LITERAL-VALUE-7f3a"

func TestAConfigBackupKeepsTheModeOfTheFileAndNoTemporaryFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	body := "// the operator's note\n{\n  \"compactAt\": 80\n}\n"
	if err := os.WriteFile(path, []byte(body), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}
	doc, err := ReadDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	if setErr := doc.Set("compactAt", "70"); setErr != nil {
		t.Fatal(setErr)
	}
	backup, err := doc.Write(path)
	if err != nil {
		t.Fatalf("Write = %v, want the edit written", err)
	}
	info, err := os.Stat(backup)
	if err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("backup mode = %v, %v, want the mode of config.json (0640)", info, err)
	}
	raw, err := os.ReadFile(backup)
	if err != nil || string(raw) != body {
		t.Fatalf("backup = %q, %v, want the file as it was", raw, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("directory holds %d entries, want config.json and its backup only", len(entries))
	}
}

func TestAConfigBackupIsReplacedAndAHardLinkToItIsNotWrittenThrough(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	victim := filepath.Join(dir, "victim.txt")
	if err := os.WriteFile(victim, []byte("UNTOUCHED"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("// note\n{\"compactAt\": 80}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(victim, path+backupSuffix); err != nil {
		t.Skipf("hard links are not available here: %v", err)
	}
	doc, err := ReadDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	if setErr := doc.Set("compactAt", "70"); setErr != nil {
		t.Fatal(setErr)
	}
	if _, writeErr := doc.Write(path); writeErr != nil {
		t.Fatalf("Write = %v", writeErr)
	}
	raw, err := os.ReadFile(victim)
	if err != nil || string(raw) != "UNTOUCHED" {
		t.Fatalf("the file a hard link points to = %q, %v, want it untouched", raw, err)
	}
}

func TestAConfigSetRefusedForALiteralKeyWritesNoBackupAndNoOtherCopy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	body := "// the operator's note\n{\n  \"keys\": {\"providers\": {\"anthropic\": {\"sources\": [{\"name\": \"main\", \"key\": \"" + knownLiteral + "\"}]}}},\n  \"compactAt\": 80\n}\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := ReadDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	if setErr := doc.Set("compactAt", "70"); setErr != nil {
		t.Fatal(setErr)
	}
	_, err = doc.Write(path)
	if literal, isLiteral := errors.AsType[LiteralKeyError](err); !isLiteral || literal.Source != "main" || !errors.Is(err, ErrKeysLiteral) {
		t.Fatalf("Write = %v, want a LiteralKeyError for the source main", err)
	}
	if strings.Contains(err.Error(), knownLiteral) {
		t.Fatalf("the refusal shows the value: %v", err)
	}
	if err := requireOnlyFileHolding(t, dir, knownLiteral, "config.json"); err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(path + backupSuffix); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("a backup was written beside the refused file: %v", statErr)
	}
}

func requireOnlyFileHolding(t *testing.T, dir, value, only string) error {
	t.Helper()
	return filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if strings.Contains(string(raw), value) && filepath.Base(path) != only {
			t.Errorf("%s holds the value %q", path, value)
		}
		return nil
	})
}
