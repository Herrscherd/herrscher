package vault

import "testing"

func TestIsSecretEnvClassifiesTheNameOfAVariable(t *testing.T) {
	cases := map[string]bool{
		"TZ":                     false,
		"LANG":                   false,
		"LC_ALL":                 false,
		"LC_CTYPE":               false,
		"LC_COLLATE":             false,
		"LC_MESSAGES":            false,
		"LC_MONETARY":            false,
		"LC_NUMERIC":             false,
		"LC_TIME":                false,
		"LC_API_TOKEN":           true,
		"LC_SECRET":              true,
		"GATEWAY_BOT_TOKEN_ID":   true,
		"PASSWORD_ID":            true,
		"TELEGRAM_BOT_TOKEN_CMD": true,
		"GIT_CREDENTIAL_CMD":     true,
		"GATEWAY_USER_ID":        false,
		"HERRSCHER_OWNER_ID":     false,
		"CLAUDE_CODE_CMD":        false,
		"ANTHROPIC_BASE_URL":     false,
		"ANTHROPIC_API_KEY":      true,
		"GATEWAY_BOT_TOKEN":      true,
		"DATABASE_URL":           true,
		"API_KEY_BASE_URL":       true,
		"HERRSCHER_PORT":         false,
		"MEMORY_LIMIT":           false,
		"SOMETHING_UNMARKED":     true,
	}
	for name, want := range cases {
		if got := IsSecretEnv(name); got != want {
			t.Errorf("IsSecretEnv(%s) = %v, want %v", name, got, want)
		}
	}
}

func TestIsSecretEnvValueRefusesOnlyABaseURLWithAPassword(t *testing.T) {
	cases := map[string]struct {
		key   string
		value string
		want  bool
	}{
		"base URL without credentials":                {"ANTHROPIC_BASE_URL", "https://api.example.com/v1", false},
		"base URL with a user and password":           {"ANTHROPIC_BASE_URL", "https://user:hunter2@api.example.com", true},
		"base URL with a user only":                   {"ANTHROPIC_BASE_URL", "https://user@api.example.com", false},
		"base URL with an empty password":             {"ANTHROPIC_BASE_URL", "https://user:@api.example.com", false},
		"base URL without scheme":                     {"ANTHROPIC_BASE_URL", "user:pass@api.example.com", true},
		"at sign in the path only":                    {"ANTHROPIC_BASE_URL", "https://api.example.com/v1@x", false},
		"locale value":                                {"LANG", "fr_FR.UTF-8", false},
		"secret name with a plain value":              {"GATEWAY_BOT_TOKEN", "abc", true},
		"base URL with a token in the query":          {"ANTHROPIC_BASE_URL", "https://h.example/v1?token=abc", true},
		"base URL with a mixed case secret parameter": {"ANTHROPIC_BASE_URL", "https://h.example/?Access_Token=abc", true},
		"base URL with an api key in the query":       {"ANTHROPIC_BASE_URL", "https://h.example/?page=2&api_key=abc", true},
		"base URL with a signature in the query":      {"ANTHROPIC_BASE_URL", "https://h.example/?sig=abc", true},
		"base URL with an empty secret parameter":     {"ANTHROPIC_BASE_URL", "https://h.example/?token=", false},
		"base URL with an unrelated query":            {"ANTHROPIC_BASE_URL", "https://h.example/?page=2", false},
		"base URL with a secret after the fragment":   {"ANTHROPIC_BASE_URL", "https://h.example/#token=abc", false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := IsSecretEnvValue(tc.key, tc.value); got != tc.want {
				t.Fatalf("IsSecretEnvValue(%s, %q) = %v, want %v", tc.key, tc.value, got, tc.want)
			}
		})
	}
}
