package host

import (
	"errors"
	"os"
	"strings"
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

func TestEnvGetOfAHandWrittenSecretLineDoesNotSayTheFileLacksIt(t *testing.T) {
	_, envFile := useEnvState(t)
	if err := os.WriteFile(envFile, []byte("GATEWAY_BOT_TOKEN=hand-written\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := runEnvVerb(t, envFile, "get", map[string]string{paramKey: "GATEWAY_BOT_TOKEN"})
	if !errors.Is(err, errEnvNoSuchSecret) {
		t.Fatalf("env get of a hand-written secret line = %v, want errEnvNoSuchSecret", err)
	}
	if strings.Contains(err.Error(), "does not set") {
		t.Fatalf("env get says the file does not set a line it holds: %v", err)
	}
}
