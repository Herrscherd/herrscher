package manage

import (
	"strings"
	"testing"
)

const sample = `package main

import (
	// herrscher:plugins
	_ "example.com/alder"
	_ "example.com/birch"
	// herrscher:end
)
`

func TestListPlugins(t *testing.T) {
	mods, err := listPlugins(testMessages(), sample)
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) != 2 || mods[0] != "example.com/alder" {
		t.Fatalf("unexpected modules: %v", mods)
	}
}

func TestAddPluginInserts(t *testing.T) {
	out, changed, err := addPlugin(testMessages(), sample, "example.com/hazel")
	if err != nil || !changed {
		t.Fatalf("add failed: changed=%v err=%v", changed, err)
	}
	mods, err := listPlugins(testMessages(), out)
	if err != nil {
		t.Fatalf("list plugins: %v", err)
	}
	if len(mods) != 3 || mods[2] != "example.com/hazel" {
		t.Fatalf("module not appended at end: %v", mods)
	}
	if !strings.Contains(out, endMarker) {
		t.Fatal("end marker lost after add")
	}
}

func TestAddPluginIdempotent(t *testing.T) {
	_, changed, err := addPlugin(testMessages(), sample, "example.com/birch")
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("adding an existing module should be a no-op")
	}
}

func TestRemovePlugin(t *testing.T) {
	out, changed, err := removePlugin(testMessages(), sample, "example.com/birch")
	if err != nil || !changed {
		t.Fatalf("remove failed: changed=%v err=%v", changed, err)
	}
	mods, err := listPlugins(testMessages(), out)
	if err != nil {
		t.Fatalf("list plugins: %v", err)
	}
	if len(mods) != 1 || mods[0] != "example.com/alder" {
		t.Fatalf("wrong module removed: %v", mods)
	}
}

func TestRemovePluginAbsent(t *testing.T) {
	_, changed, err := removePlugin(testMessages(), sample, "example.com/acme/nope")
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("removing an absent module should be a no-op")
	}
}

func TestMissingMarkersError(t *testing.T) {
	if _, err := listPlugins(testMessages(), "package main\n"); err == nil {
		t.Fatal("expected error when markers are missing")
	}
}
