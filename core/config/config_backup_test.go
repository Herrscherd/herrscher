package config

import (
	"os"
	"path/filepath"
	"testing"
)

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
