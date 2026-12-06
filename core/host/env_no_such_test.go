package host

import (
	"errors"
	"testing"
)

func TestEnvNoSuchKeyNamesAPlainVariableTheFileDoesNotSet(t *testing.T) {
	_, envFile := useEnvState(t)
	if _, err := runEnvVerb(t, envFile, "set", map[string]string{paramKey: "HERRSCHER_OTHER", paramValue: "1"}); err != nil {
		t.Fatal(err)
	}
	for _, verb := range []string{"get", "unset"} {
		_, err := runEnvVerb(t, envFile, verb, map[string]string{paramKey: "HERRSCHER_FOO"})
		if !errors.Is(err, errEnvNoSuchKey) || errors.Is(err, errEnvNoSuchSecret) {
			t.Fatalf("env %s of a plain name the file does not set = %v, want errEnvNoSuchKey", verb, err)
		}
	}
}

func TestEnvNoSuchSecretNamesASecretTheVaultDoesNotHold(t *testing.T) {
	_, envFile := useEnvState(t)
	if _, err := runEnvVerb(t, envFile, "set", map[string]string{paramKey: "HERRSCHER_OTHER", paramValue: "1"}); err != nil {
		t.Fatal(err)
	}
	for _, verb := range []string{"get", "unset"} {
		_, err := runEnvVerb(t, envFile, verb, map[string]string{paramKey: "GATEWAY_BOT_TOKEN"})
		if !errors.Is(err, errEnvNoSuchSecret) || errors.Is(err, errEnvNoSuchKey) {
			t.Fatalf("env %s of a secret the vault does not hold = %v, want errEnvNoSuchSecret", verb, err)
		}
	}
}
