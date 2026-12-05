package vault

import "testing"

func TestIsSecretEnvClassifiesTheNameOfAVariable(t *testing.T) {
	cases := map[string]bool{
		"TZ":                 false,
		"LANG":               false,
		"LC_ALL":             false,
		"LC_TIME":            false,
		"DISCORD_BOT_ID":     false,
		"CLAUDE_CODE_CMD":    false,
		"ANTHROPIC_BASE_URL": false,
		"DISCORD_BOT_TOKEN":  true,
		"ANTHROPIC_API_KEY":  true,
		"DATABASE_URL":       true,
		"HERRSCHER_PORT":     false,
		"SOMETHING_UNMARKED": true,
		"MEMORY_LIMIT":       false,
	}
	for name, want := range cases {
		if got := IsSecretEnv(name); got != want {
			t.Errorf("IsSecretEnv(%s) = %v, want %v", name, got, want)
		}
	}
}

func TestIsSecretEnvValueRefusesABaseURLThatCarriesCredentials(t *testing.T) {
	cases := map[string]struct {
		key   string
		value string
		want  bool
	}{
		"base URL without credentials":      {"ANTHROPIC_BASE_URL", "https://api.example.com/v1", false},
		"base URL with a user and password": {"ANTHROPIC_BASE_URL", "https://user:hunter2@api.example.com", true},
		"base URL with a user only":         {"ANTHROPIC_BASE_URL", "https://user@api.example.com", true},
		"locale value":                      {"LANG", "fr_FR.UTF-8", false},
		"secret name with a plain value":    {"DISCORD_BOT_TOKEN", "abc", true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := IsSecretEnvValue(tc.key, tc.value); got != tc.want {
				t.Fatalf("IsSecretEnvValue(%s, %q) = %v, want %v", tc.key, tc.value, got, tc.want)
			}
		})
	}
}
