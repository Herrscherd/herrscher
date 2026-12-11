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
		"BANYAN_CODE_CMD":        false,
		"ARBOR_BASE_URL":         false,
		"ARBOR_API_KEY":          true,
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
