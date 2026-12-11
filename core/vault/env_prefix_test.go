package vault

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestAPluginDeclaredEnvPrefixMakesItsVariablesPlain(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}

	if !IsSecretEnv("NOTEBOOK_VAULT") {
		t.Fatal("NOTEBOOK_VAULT is plain before any plugin declares the NOTEBOOK_ prefix")
	}
	contracts.Default.Register(contracts.Plugin{Manifest: contracts.Manifest{
		Kind:        "notebook",
		Category:    contracts.CategoryMemory,
		EnvPrefixes: []string{"NOTEBOOK_"},
	}})
	if IsSecretEnv("NOTEBOOK_VAULT") {
		t.Fatal("NOTEBOOK_VAULT is secret once a plugin declares the NOTEBOOK_ prefix")
	}
}

func TestARefusedEnvPrefixClearsNothing(t *testing.T) {
	tests := []struct {
		name   string
		prefix string
	}{
		{name: "the empty prefix", prefix: ""},
		{name: "a prefix under three characters", prefix: "A"},
		{name: "a name without its trailing underscore", prefix: "HOME"},
		{name: "a lower case prefix", prefix: "aws_"},
		{name: "a reserved family", prefix: "LD_"},
	}
	names := []string{"HOME", "AWS_REGION", "ZZZ_VALUE", "DATABASE_HOST", "LD_PRELOAD"}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			saved := contracts.Default
			t.Cleanup(func() { contracts.Default = saved })
			contracts.Default = contracts.Registry{}
			before := make(map[string]bool, len(names))
			for _, name := range names {
				before[name] = IsSecretEnv(name)
			}
			contracts.Default.Register(contracts.Plugin{Manifest: contracts.Manifest{
				Kind:        "fake-prefix",
				Category:    contracts.CategoryMemory,
				EnvPrefixes: []string{tc.prefix},
			}})
			if contracts.Default.Refusals() == nil {
				t.Fatalf("the prefix %q is accepted, want it refused", tc.prefix)
			}
			for _, name := range names {
				if got := IsSecretEnv(name); got != before[name] {
					t.Fatalf("IsSecretEnv(%s) = %v after the refused prefix %q, want %v", name, got, tc.prefix, before[name])
				}
			}
		})
	}
}

func TestADeclaredPrefixNeverClearsANameCarryingASecretMarker(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	contracts.Default.Register(contracts.Plugin{Manifest: contracts.Manifest{
		Kind:        "fake-auth",
		Category:    contracts.CategoryMemory,
		EnvPrefixes: []string{"AUTHSVC_"},
	}})
	if contracts.Default.Refusals() != nil {
		t.Fatal("AUTHSVC_ is well formed and must be accepted")
	}
	if !IsSecretEnv("AUTHSVC_HOST") {
		t.Fatal("AUTHSVC_HOST carries the AUTH marker and must stay a secret under its declared prefix")
	}
}
