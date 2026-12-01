package config

import (
	"os"
	"path/filepath"
	"testing"
)

func loadStablePrefixConfig(t *testing.T, body string) Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return c
}

func TestStablePrefixIsOffWhenNotConfiguredOn(t *testing.T) {
	cases := map[string]string{
		"absent":   `{}`,
		"no flag":  `{"stablePrefix":{}}`,
		"disabled": `{"stablePrefix":{"enabled":false}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if loadStablePrefixConfig(t, body).StablePrefixEnabled() {
				t.Fatalf("StablePrefixEnabled() = true for %s, want the default off", name)
			}
		})
	}
}

func TestStablePrefixIsOnOnlyWhenEnabledIsTrue(t *testing.T) {
	if !loadStablePrefixConfig(t, `{"stablePrefix":{"enabled":true}}`).StablePrefixEnabled() {
		t.Fatal("StablePrefixEnabled() = false for enabled true, want on")
	}
}
