package vault

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestAPluginDeclaredEnvPrefixMakesItsVariablesPlain(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}

	if !IsSecretEnv("OBSIDIAN_VAULT") {
		t.Fatal("OBSIDIAN_VAULT is plain before any plugin declares the OBSIDIAN_ prefix")
	}
	contracts.Default.Register(contracts.Plugin{Manifest: contracts.Manifest{
		Kind:        "obsidian",
		Category:    contracts.CategoryMemory,
		EnvPrefixes: []string{"OBSIDIAN_"},
	}})
	if IsSecretEnv("OBSIDIAN_VAULT") {
		t.Fatal("OBSIDIAN_VAULT is secret once a plugin declares the OBSIDIAN_ prefix")
	}
}
