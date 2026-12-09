package main

import (
	"bytes"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestAPluginRefusedAtRegistrationStopsTheHost(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	var stderr bytes.Buffer
	if refuseRefusedPlugins(&stderr) {
		t.Fatal("a registry with no refusal must not stop the host")
	}
	contracts.Default.Register(contracts.Plugin{Manifest: contracts.Manifest{
		Kind:        "fake-refused",
		Category:    contracts.CategoryMemory,
		EnvPrefixes: []string{"HOME"},
	}})
	if !refuseRefusedPlugins(&stderr) {
		t.Fatal("a refused env prefix must stop the host at startup")
	}
	if !strings.Contains(stderr.String(), "HOME") {
		t.Fatalf("stderr = %q, want the refused prefix named", stderr.String())
	}
}
