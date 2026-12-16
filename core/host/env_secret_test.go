package host

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/vault"
)

const envSecretValue = "sk-env-secret-sentinel-5e1d"

func runEnvVerb(t *testing.T, path, verb string, args map[string]string) (string, error) {
	t.Helper()
	cmds := mustCmds(envVerbs(clitext.NewMessages(), func() i18n.Language { return i18n.English }, func() string { return path }, newEditLock(), nil))
	for index := range cmds {
		cmd := &cmds[index]
		if cmd.Path[1] != verb {
			continue
		}
		result, err := cmd.Run(t.Context(), contracts.Input{Args: args})
		if err != nil {
			return "", err
		}
		text, ok := result.Data().(string)
		if !ok {
			t.Fatalf("env %s replied %T, want a string", verb, result.Data())
		}
		return text, nil
	}
	t.Fatalf("no env %s verb", verb)
	return "", nil
}

func useEnvState(t *testing.T) (string, string) {
	t.Helper()
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	return stateDir, filepath.Join(stateDir, "herrscher.env")
}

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
	if got != "GATEWAY_BOT_TOKEN="+hiddenEnvValue {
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
	if _, err := runEnvVerb(t, envFile, "unset", map[string]string{paramKey: "GATEWAY_BOT_TOKEN"}); !errors.Is(err, errEnvNoSuchSecret) {
		t.Fatalf("second env unset = %v, want errEnvNoSuchSecret", err)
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
	if _, err := runEnvVerb(t, envFile, "set", map[string]string{paramKey: "GATEWAY_BOT_TOKEN", paramValue: strings.Repeat("x", EnvFileLineMax)}); err != nil {
		t.Fatalf("env set of a long secret = %v, want it stored in the vault", err)
	}
	_, err := runEnvVerb(t, envFile, "set", map[string]string{paramKey: "GATEWAY_BOT_TOKEN", paramValue: "a\x00b"})
	if !errors.Is(err, errEnvValue) {
		t.Fatalf("env set of a secret with a NUL = %v, want errEnvValue", err)
	}
}

func TestCheckEnvFileValueStopsAtTheLineLimit(t *testing.T) {
	const key = "HERRSCHER_OWNER_ID"
	const framing = 3
	longest := strings.Repeat("x", EnvFileLineMax-len(key)-framing-1)
	if err := checkEnvFileValue(key, longest); err != nil {
		t.Fatalf("the longest value that fits = %v, want nil", err)
	}
	if err := checkEnvFileValue(key, longest+"x"); !errors.Is(err, errEnvValueTooLong) {
		t.Fatalf("one byte over the line limit = %v, want errEnvValueTooLong", err)
	}
}

func TestEnvSetRefusesALineBreakNulOrOverlongValue(t *testing.T) {
	_, envFile := useEnvState(t)
	cases := map[string]error{
		"first\nsecond":                     errEnvValue,
		"a\x00b":                            errEnvValue,
		strings.Repeat("x", EnvFileLineMax): errEnvValueTooLong,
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
