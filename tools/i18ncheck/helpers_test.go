package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func textsOf(found []finding) []string {
	texts := make([]string, 0, len(found))
	for _, sentence := range found {
		texts = append(texts, sentence.text)
	}
	slices.Sort(texts)
	return texts
}

func collectMutant(t *testing.T, directory, file, source string) map[string][]finding {
	t.Helper()
	root := t.TempDir()
	target := filepath.Join(root, filepath.FromSlash(directory))
	if err := os.MkdirAll(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, file), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	found, err := collect(root, []string{directory})
	if err != nil {
		t.Fatal(err)
	}
	return found
}
