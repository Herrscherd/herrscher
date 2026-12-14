package host

import (
	"errors"
	"os"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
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

func TestEnvGetOfAMissingKeyCarriesTheEntityNotFoundCode(t *testing.T) {
	_, envFile := useEnvState(t)
	_, err := runEnvVerb(t, envFile, "get", map[string]string{paramKey: "HERRSCHER_FOO"})
	noticed, ok := errors.AsType[contracts.NoticeError](err)
	if !ok {
		t.Fatalf("env get of a missing key = %v, want a refusal that carries a contract code", err)
	}
	if got := noticed.Notice().Code; got != contracts.CodeEntityNotFound {
		t.Fatalf("env get of a missing key carries code %v, want CodeEntityNotFound", got)
	}
	if !errors.Is(err, errEnvNoSuchKey) {
		t.Fatalf("env get of a missing key = %v, want it to match errEnvNoSuchKey", err)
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

func TestEnvNoSuchSecretCarriesTheEntityNotFoundCode(t *testing.T) {
	_, envFile := useEnvState(t)
	if _, err := runEnvVerb(t, envFile, "set", map[string]string{paramKey: "HERRSCHER_OTHER", paramValue: "1"}); err != nil {
		t.Fatal(err)
	}
	for _, verb := range []string{"get", "unset"} {
		_, err := runEnvVerb(t, envFile, verb, map[string]string{paramKey: "GATEWAY_BOT_TOKEN"})
		noticed, ok := errors.AsType[contracts.NoticeError](err)
		if !ok {
			t.Fatalf("env %s of a secret the vault does not hold = %v, want a refusal that carries a contract code", verb, err)
		}
		if got := noticed.Notice().Code; got != contracts.CodeEntityNotFound {
			t.Fatalf("env %s of a secret the vault does not hold carries code %v, want CodeEntityNotFound", verb, got)
		}
	}
}
