package mcpweight

import (
	"strings"
	"testing"
)

func TestInheritOnlyKeepsTheNamedVariablesAndTheServersOwn(t *testing.T) {
	t.Setenv("MCPWEIGHT_KEEP", "yes")
	t.Setenv("MCPWEIGHT_DROP", "secret")
	cfg := settingsOf([]Option{InheritOnly("MCPWEIGHT_KEEP", "MCPWEIGHT_MISSING")})
	env := strings.Join(environment(cfg.base(), map[string]string{"OWN": "1"}, "/scratch"), "\n")
	for _, want := range []string{"MCPWEIGHT_KEEP=yes", "OWN=1"} {
		if !strings.Contains(env, want) {
			t.Fatalf("environment misses %s:\n%s", want, env)
		}
	}
	if strings.Contains(env, "MCPWEIGHT_DROP") || strings.Contains(env, "MCPWEIGHT_MISSING") {
		t.Fatalf("environment leaks a variable outside the list:\n%s", env)
	}
}

func TestWithoutOptionTheWholeEnvironmentIsInherited(t *testing.T) {
	t.Setenv("MCPWEIGHT_DROP", "kept-for-weight")
	cfg := settingsOf(nil)
	if !strings.Contains(strings.Join(cfg.base(), "\n"), "MCPWEIGHT_DROP=kept-for-weight") {
		t.Fatal("mcp weight without the option must keep inheriting the whole environment")
	}
}
