package mcp

import (
	"errors"
	"strings"
	"testing"
)

func TestValidName(t *testing.T) {
	cases := map[string]bool{
		"docs":                        true,
		"docs-2_b":                    true,
		"9lives":                      true,
		"":                            false,
		"-docs":                       false,
		"_docs":                       false,
		"my.server":                   false,
		"with space":                  false,
		"slash/name":                  false,
		"ünïcode":                     false,
		"a" + strings.Repeat("b", 32): false,
		"a" + strings.Repeat("b", 31): true,
	}
	for name, want := range cases {
		if got := ValidName(name); got != want {
			t.Errorf("ValidName(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestCheckEnvKeyRefusesEachBadName(t *testing.T) {
	cases := []struct {
		name   string
		key    string
		reason EnvKeyReason
	}{
		{name: "empty", key: "", reason: EnvKeyEmpty},
		{name: "equal sign", key: "A=B", reason: EnvKeyEquals},
		{name: "NUL", key: "A\x00B", reason: EnvKeyNUL},
		{name: "line feed", key: "A\nB", reason: EnvKeyNewline},
		{name: "carriage return", key: "A\rB", reason: EnvKeyNewline},
		{name: "space the vault refuses", key: "A B", reason: EnvKeyVault},
		{name: "too long for a vault name", key: strings.Repeat("K", 60), reason: EnvKeyVault},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckEnvKey("docs", tc.key)
			keyErr, ok := errors.AsType[*InvalidEnvKeyError](err)
			if !ok || keyErr.Reason != tc.reason {
				t.Fatalf("CheckEnvKey = %v, want reason %q", err, tc.reason)
			}
		})
	}
	if err := CheckEnvKey("docs", "API_TOKEN"); err != nil {
		t.Fatalf("a plain name must pass: %v", err)
	}
}
