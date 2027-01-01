package vendortest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestATurnIsCountedBeforeItsPromptIsAnnounced(t *testing.T) {
	takers := map[string]func(files Files) (Turn, error){
		"claude": func(files Files) (Turn, error) { return (&replay{files: files}).takeTurn("salut") },
		"vendor": func(files Files) (Turn, error) { return (&vendor{files: files}).takeTurn("salut") },
	}
	for name, take := range takers {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			files := Files{Log: dir, Turns: filepath.Join(dir, "turns")}
			if _, err := take(files); err == nil {
				t.Fatal("the prompt was announced in a log that cannot be written")
			}
			counted, err := os.ReadFile(files.Turns)
			if err != nil || string(counted) != "1" {
				t.Fatalf("count = %q (%v), want the turn counted before its prompt is announced", counted, err)
			}
		})
	}
}
