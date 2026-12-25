package settingscmd

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/envfile"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/settings"
	"github.com/Herrscherd/herrscher/core/vault"
)

func TestEnvSetOfASecretGoesToTheVault(t *testing.T) {
	_, envFile := useEnvState(t)
	if _, err := runEnvVerb(t, envFile, "set", map[string]string{paramKey: "GATEWAY_BOT_TOKEN", paramValue: envSecretValue}); err != nil {
		t.Fatalf("env set of a secret: %v", err)
	}
	opened, err := vault.Open(t.Context(), vault.DefaultDir())
	if err != nil {
		t.Fatal(err)
	}
	got, err := opened.Value(vault.EnvName("GATEWAY_BOT_TOKEN"))
	if err != nil || got != envSecretValue {
		t.Fatalf("vault holds %q, %v; want the secret", got, err)
	}
	if _, statErr := os.Stat(envFile); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("env set of a secret wrote the env file: %v", statErr)
	}
}

func TestEnvSetOfASettingStaysInTheFile(t *testing.T) {
	_, envFile := useEnvState(t)
	if _, err := runEnvVerb(t, envFile, "set", map[string]string{paramKey: "HERRSCHER_OWNER_ID", paramValue: "owner-7"}); err != nil {
		t.Fatalf("env set of a setting: %v", err)
	}
	raw, err := os.ReadFile(envFile)
	if err != nil || !strings.Contains(string(raw), "HERRSCHER_OWNER_ID=owner-7") {
		t.Fatalf("env file = %q, %v; want the setting", raw, err)
	}
	names, err := vault.EnvNames(t.Context(), vault.DefaultDir())
	if err != nil || len(names) != 0 {
		t.Fatalf("vault env names = %v, %v; want none", names, err)
	}
}

func TestEnvGetShowsASecretHidden(t *testing.T) {
	_, envFile := useEnvState(t)
	if _, err := runEnvVerb(t, envFile, "set", map[string]string{paramKey: "GATEWAY_BOT_TOKEN", paramValue: envSecretValue}); err != nil {
		t.Fatal(err)
	}
	got, err := runEnvVerb(t, envFile, "get", map[string]string{paramKey: "GATEWAY_BOT_TOKEN"})
	if err != nil {
		t.Fatalf("env get of a secret: %v", err)
	}
	if got != "GATEWAY_BOT_TOKEN="+hiddenValue {
		t.Fatalf("env get = %q, want the secret hidden", got)
	}
	all, err := runEnvVerb(t, envFile, "get", nil)
	if err != nil || strings.Contains(all, envSecretValue) {
		t.Fatalf("env get of everything = %q, %v; want no value", all, err)
	}
}

func TestEnvUnsetRemovesTheVaultSecret(t *testing.T) {
	_, envFile := useEnvState(t)
	if _, err := runEnvVerb(t, envFile, "set", map[string]string{paramKey: "GATEWAY_BOT_TOKEN", paramValue: envSecretValue}); err != nil {
		t.Fatal(err)
	}
	if _, err := runEnvVerb(t, envFile, "unset", map[string]string{paramKey: "GATEWAY_BOT_TOKEN"}); err != nil {
		t.Fatalf("env unset of a secret: %v", err)
	}
	opened, err := vault.Open(t.Context(), vault.DefaultDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := opened.Value(vault.EnvName("GATEWAY_BOT_TOKEN")); !errors.Is(err, vault.ErrNotFound) {
		t.Fatalf("Value after unset = %v, want vault.ErrNotFound", err)
	}
	if _, err := runEnvVerb(t, envFile, "unset", map[string]string{paramKey: "GATEWAY_BOT_TOKEN"}); !errors.Is(err, settings.ErrNoSuchSecret) {
		t.Fatalf("second env unset = %v, want settings.ErrNoSuchSecret", err)
	}
}

func TestNoPlaintextSecretIsWrittenToTheStateDirectory(t *testing.T) {
	stateDir, envFile := useEnvState(t)
	for _, args := range []map[string]string{
		{paramKey: "GATEWAY_BOT_TOKEN", paramValue: envSecretValue},
		{paramKey: "HERRSCHER_WEBHOOK_SECRET", paramValue: envSecretValue + "-webhook"},
	} {
		if _, err := runEnvVerb(t, envFile, "set", args); err != nil {
			t.Fatalf("env set %s: %v", args[paramKey], err)
		}
	}
	if _, err := runEnvVerb(t, envFile, "get", nil); err != nil {
		t.Fatalf("env get: %v", err)
	}
	err := filepath.WalkDir(stateDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		data, readErr := os.ReadFile(filepath.Clean(path))
		if readErr != nil {
			return readErr
		}
		if strings.Contains(string(data), envSecretValue) {
			t.Errorf("%s holds the env secret in plain text", path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk state directory: %v", err)
	}
}

func TestEnvSetOfASecretAcceptsALongValueButNotANul(t *testing.T) {
	_, envFile := useEnvState(t)
	if _, err := runEnvVerb(t, envFile, "set", map[string]string{paramKey: "GATEWAY_BOT_TOKEN", paramValue: strings.Repeat("x", envfile.LineMax)}); err != nil {
		t.Fatalf("env set of a long secret = %v, want it stored in the vault", err)
	}
	_, err := runEnvVerb(t, envFile, "set", map[string]string{paramKey: "GATEWAY_BOT_TOKEN", paramValue: "a\x00b"})
	if !errors.Is(err, envfile.ErrValue) {
		t.Fatalf("env set of a secret with a NUL = %v, want envfile.ErrValue", err)
	}
}

func TestEnvSetRefusesALineBreakNulOrOverlongValue(t *testing.T) {
	_, envFile := useEnvState(t)
	cases := map[string]error{
		"first\nsecond":                      envfile.ErrValue,
		"a\x00b":                             envfile.ErrValue,
		strings.Repeat("x", envfile.LineMax): envfile.ErrValueTooLong,
	}
	for value, want := range cases {
		_, err := runEnvVerb(t, envFile, "set", map[string]string{paramKey: "HERRSCHER_OWNER_ID", paramValue: value})
		if !errors.Is(err, want) {
			t.Fatalf("env set of a value of %d bytes = %v, want %v", len(value), err, want)
		}
	}
	if _, statErr := os.Stat(envFile); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("a refused value wrote the env file: %v", statErr)
	}
}

func TestASessionNeverWritesASecretButWritesASetting(t *testing.T) {
	_, envFile := useEnvState(t)
	built := newRig(t, envFile, nil)
	session := authz.WithPrincipal(t.Context(), authz.SessionPrincipal("revue"))
	for _, argv := range [][]string{{"set", "--key", "GATEWAY_BOT_TOKEN", "--value", envSecretValue}, {"unset", "--key", "GATEWAY_BOT_TOKEN"}} {
		if _, err := built.run(session, append([]string{familyEnv}, argv...)...); !errors.Is(err, settings.ErrSecretFromSession) {
			t.Fatalf("a session running env %s of a secret = %v, want ErrSecretFromSession", argv[0], err)
		}
	}
	if _, err := built.run(session, familyEnv, verbSet, "--key", "HERRSCHER_OWNER_ID", "--value", "owner-7"); err != nil {
		t.Fatalf("a session setting a plain variable: %v", err)
	}
}

func TestEnvRequestCarriesTheVariableAndTheReasonToTheOperator(t *testing.T) {
	_, envFile := useEnvState(t)
	built := newRig(t, envFile, nil)
	session := authz.WithPrincipal(t.Context(), authz.SessionPrincipal("revue"))
	if _, err := built.run(session, familyEnv, verbRequest, "--key", "GATEWAY_BOT_TOKEN", "--reason", " to reach the desk "); err != nil {
		t.Fatalf("env request: %v", err)
	}
	if want := []string{"revue", "GATEWAY_BOT_TOKEN", "to reach the desk"}; !slices.Equal(built.asked, want) {
		t.Fatalf("the operator was asked %q, want %q", built.asked, want)
	}
}

func TestEnvRequestRefusesATerminalABadNameAndAnUnheardRequest(t *testing.T) {
	_, envFile := useEnvState(t)
	built := newRig(t, envFile, nil)
	session := authz.WithPrincipal(t.Context(), authz.SessionPrincipal("revue"))
	if _, err := built.run(t.Context(), familyEnv, verbRequest, "--key", "GATEWAY_BOT_TOKEN"); !errors.Is(err, errRequestOutside) {
		t.Fatalf("env request from a terminal = %v, want errRequestOutside", err)
	}
	if _, err := built.run(session, familyEnv, verbRequest, "--key", "4-NOT A NAME"); !errors.Is(err, envfile.ErrKey) {
		t.Fatalf("env request of a bad name = %v, want ErrKey", err)
	}
	built.unheard = errUnheard
	if _, err := built.run(session, familyEnv, verbRequest, "--key", "GATEWAY_BOT_TOKEN"); !errors.Is(err, errUnheard) {
		t.Fatalf("env request nobody reads = %v, want errUnheard", err)
	}
}
