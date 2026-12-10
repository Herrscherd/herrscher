package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type catalogEntry struct {
	ID    string `json:"id"`
	One   string `json:"one"`
	Other string `json:"other"`
}

func TestEveryCountedCatalogMessageHasASingular(t *testing.T) {
	catalogs := catalogFiles(t)
	if len(catalogs) == 0 {
		t.Fatal("no catalog found")
	}
	for _, path := range catalogs {
		for _, entry := range readCatalog(t, path) {
			if strings.Contains(entry.Other, "{{.Count}}") && entry.One == "" {
				t.Errorf("%s: %s counts but has no singular, so it fails to render at 1", path, entry.ID)
			}
		}
	}
}

func catalogFiles(t *testing.T) []string {
	t.Helper()
	var catalogs []string
	for _, root := range []string{"core", "platformtext", "plugins", "tools"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && filepath.Ext(path) == ".json" && filepath.Base(filepath.Dir(path)) == "locales" {
				catalogs = append(catalogs, path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return catalogs
}

func readCatalog(t *testing.T, path string) []catalogEntry {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var entries []catalogEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return entries
}
