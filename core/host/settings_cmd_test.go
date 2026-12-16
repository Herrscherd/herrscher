package host

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/vault"
)

const settingsSecretValue = "s3cret-settings-value"

func settingsFixture() []contracts.Plugin {
	return []contracts.Plugin{{Manifest: contracts.Manifest{
		Kind: "fixture",
		Config: []contracts.Setting{
			{Key: "port", Env: "HERRSCHER_FIXTURE_PORT", Kind: contracts.SettingNumber, Default: "8080"},
			{Key: "name", Env: "HERRSCHER_FIXTURE_NAME", Default: "herrscher"},
			{Key: "token", Env: "FIXTURE_TOKEN", Kind: contracts.SettingSecret, Default: "not-shown"},
			{Key: "orphan"},
			{Key: "apitoken", Env: "FIXTURE_API_TOKEN"},
		},
	}}}
}

func runSettingsVerb(ctx context.Context, t *testing.T, path, verb string, plugins []contracts.Plugin, args map[string]string) (string, error) {
	t.Helper()
	cmds := mustCmds(settingsVerbs(clitext.NewMessages(), func() i18n.Language { return i18n.English }, func() string { return path }, newEditLock(), func() []contracts.Plugin { return plugins }))
	for index := range cmds {
		if cmds[index].Path[1] != verb {
			continue
		}
		result, err := cmds[index].Run(ctx, contracts.Input{Args: args})
		if err != nil {
			return "", err
		}
		text, ok := result.Data().(string)
		if !ok {
			t.Fatalf("settings %s replied %T, want a string", verb, result.Data())
		}
		return text, nil
	}
	t.Fatalf("no settings %s verb", verb)
	return "", nil
}

func settingsValuesOf(t *testing.T, path string) settingsValues {
	t.Helper()
	raw, err := runSettingsVerb(t.Context(), t, path, "get", settingsFixture(), map[string]string{paramSettingsPlugin: "fixture"})
	if err != nil {
		t.Fatalf("settings get: %v", err)
	}
	var values settingsValues
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		t.Fatalf("settings get replied %q: %v", raw, err)
	}
	return values
}

func settingValueNamed(values settingsValues, key string) settingValueView {
	for _, view := range values.Settings {
		if view.Key == key {
			return view
		}
	}
	return settingValueView{}
}

func TestSettingsDescribeShowsTheKindAndNeverTheSecretDefault(t *testing.T) {
	_, envFile := useEnvState(t)
	raw, err := runSettingsVerb(t.Context(), t, envFile, "describe", settingsFixture(), map[string]string{paramSettingsPlugin: "fixture"})
	if err != nil {
		t.Fatalf("settings describe: %v", err)
	}
	var described settingsDescription
	if err := json.Unmarshal([]byte(raw), &described); err != nil {
		t.Fatal(err)
	}
	if len(described.Settings) != 5 || described.Settings[0].Kind != "number" || described.Settings[0].Default != "8080" {
		t.Fatalf("describe = %+v, want the number port with its default", described.Settings)
	}
	if !described.Settings[2].Secret || described.Settings[2].Default != "" {
		t.Fatalf("describe of the secret = %+v, want a secret with no default", described.Settings[2])
	}
	if strings.Contains(string(mustJSON(t, described)), "not-shown") {
		t.Fatalf("describe exposed the default of a secret: %+v", described.Settings[2])
	}
	if described.Settings[3].Kind != "text" {
		t.Fatalf("describe of a setting without kind = %q, want text", described.Settings[3].Kind)
	}
}

func TestSettingsSetIsReadByANewInstance(t *testing.T) {
	_, envFile := useEnvState(t)
	if _, err := runSettingsVerb(t.Context(), t, envFile, "set", settingsFixture(), map[string]string{paramSettingsPlugin: "fixture", paramKey: "port", paramValue: "9000"}); err != nil {
		t.Fatalf("settings set: %v", err)
	}
	if got := settingValueNamed(settingsValuesOf(t, envFile), "port"); !got.Set || got.Value != "9000" {
		t.Fatalf("after a restart the port reads %+v, want 9000", got)
	}
}

func TestSettingsSetOfAnEmptyValueClearsThePlainSetting(t *testing.T) {
	_, envFile := useEnvState(t)
	if _, err := runSettingsVerb(t.Context(), t, envFile, "set", settingsFixture(), map[string]string{paramSettingsPlugin: "fixture", paramKey: "name", paramValue: "kept"}); err != nil {
		t.Fatal(err)
	}
	if _, err := runSettingsVerb(t.Context(), t, envFile, "set", settingsFixture(), map[string]string{paramSettingsPlugin: "fixture", paramKey: "name", paramValue: ""}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(envFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "HERRSCHER_FIXTURE_NAME=") {
		t.Fatalf("an empty value left its line in the env file: %q", raw)
	}
	if got := settingValueNamed(settingsValuesOf(t, envFile), "name"); got.Set {
		t.Fatalf("an empty value left the setting %+v, want it cleared", got)
	}
}

func TestSettingsSetRefusesAValueTheKindRejectsAndWritesNothing(t *testing.T) {
	_, envFile := useEnvState(t)
	_, err := runSettingsVerb(t.Context(), t, envFile, "set", settingsFixture(), map[string]string{paramSettingsPlugin: "fixture", paramKey: "port", paramValue: "not-a-number"})
	if !errors.Is(err, errSettingNumber) {
		t.Fatalf("settings set of a text as a number = %v, want errSettingNumber", err)
	}
	if _, statErr := os.Stat(envFile); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("a refused value wrote the env file: %v", statErr)
	}
}

func TestSettingsSetRefusesAnUndeclaredKey(t *testing.T) {
	_, envFile := useEnvState(t)
	_, err := runSettingsVerb(t.Context(), t, envFile, "set", settingsFixture(), map[string]string{paramSettingsPlugin: "fixture", paramKey: "FIXTURE_ADMIN", paramValue: "yes"})
	if !errors.Is(err, errSettingUndeclared) {
		t.Fatalf("settings set of an undeclared key = %v, want errSettingUndeclared", err)
	}
	if _, statErr := os.Stat(envFile); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("an undeclared key wrote the env file: %v", statErr)
	}
}

func TestSettingsSetRefusesASettingWithNoEnvName(t *testing.T) {
	_, envFile := useEnvState(t)
	_, err := runSettingsVerb(t.Context(), t, envFile, "set", settingsFixture(), map[string]string{paramSettingsPlugin: "fixture", paramKey: "orphan", paramValue: "x"})
	if !errors.Is(err, errSettingNoEnv) {
		t.Fatalf("settings set of a setting with no env = %v, want errSettingNoEnv", err)
	}
}

func TestSettingsSecretGoesToTheVaultAndIsNeverReadBack(t *testing.T) {
	_, envFile := useEnvState(t)
	if _, err := runSettingsVerb(t.Context(), t, envFile, "set", settingsFixture(), map[string]string{paramSettingsPlugin: "fixture", paramKey: "token", paramValue: settingsSecretValue}); err != nil {
		t.Fatalf("settings set of a secret: %v", err)
	}
	opened, err := vault.Open(t.Context(), vault.DefaultDir())
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := opened.Value(vault.EnvName("FIXTURE_TOKEN")); valueErr != nil || got != settingsSecretValue {
		t.Fatalf("vault holds %q, %v; want the secret", got, valueErr)
	}
	if _, statErr := os.Stat(envFile); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("a secret wrote the env file: %v", statErr)
	}
	raw, err := runSettingsVerb(t.Context(), t, envFile, "get", settingsFixture(), map[string]string{paramSettingsPlugin: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, settingsSecretValue) {
		t.Fatalf("settings get leaked the secret: %s", raw)
	}
	if got := settingValueNamed(settingsValuesOf(t, envFile), "token"); !got.Secret || !got.Set || got.Value != "" {
		t.Fatalf("secret reads %+v, want set and hidden", got)
	}
}

func TestSettingsSetRefusesASessionEvenForAPlainSetting(t *testing.T) {
	_, envFile := useEnvState(t)
	ctx := withSessionPrincipal(t.Context(), "session-1")
	_, err := runSettingsVerb(ctx, t, envFile, "set", settingsFixture(), map[string]string{paramSettingsPlugin: "fixture", paramKey: "port", paramValue: "9000"})
	if !errors.Is(err, errSettingSession) {
		t.Fatalf("a session set = %v, want errSettingSession", err)
	}
	if _, statErr := os.Stat(envFile); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("a session wrote the env file: %v", statErr)
	}
}

func TestSettingsGetNeverEchoesASecretWrittenByHand(t *testing.T) {
	_, envFile := useEnvState(t)
	if err := os.WriteFile(envFile, []byte("FIXTURE_TOKEN=leaked-by-hand\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, err := runSettingsVerb(t.Context(), t, envFile, "get", settingsFixture(), map[string]string{paramSettingsPlugin: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, "leaked-by-hand") {
		t.Fatalf("settings get echoed a secret line of the env file: %s", raw)
	}
	if got := settingValueNamed(settingsValuesOf(t, envFile), "token"); got.Value != "" {
		t.Fatalf("secret reads value %q, want none", got.Value)
	}
}

func TestSettingsTextWithASecretNameGoesToTheVault(t *testing.T) {
	_, envFile := useEnvState(t)
	if _, err := runSettingsVerb(t.Context(), t, envFile, "set", settingsFixture(), map[string]string{paramSettingsPlugin: "fixture", paramKey: "apitoken", paramValue: settingsSecretValue}); err != nil {
		t.Fatalf("settings set of a text named like a secret: %v", err)
	}
	opened, err := vault.Open(t.Context(), vault.DefaultDir())
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := opened.Value(vault.EnvName("FIXTURE_API_TOKEN")); valueErr != nil || got != settingsSecretValue {
		t.Fatalf("vault holds %q, %v; want the value, as env set would route it", got, valueErr)
	}
	if _, statErr := os.Stat(envFile); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("a secret-named text wrote the env file: %v", statErr)
	}
	raw, err := runSettingsVerb(t.Context(), t, envFile, "get", settingsFixture(), map[string]string{paramSettingsPlugin: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, settingsSecretValue) {
		t.Fatalf("settings get leaked the secret-named text: %s", raw)
	}
	if got := settingValueNamed(settingsValuesOf(t, envFile), "apitoken"); !got.Secret || !got.Set || got.Value != "" {
		t.Fatalf("secret-named text reads %+v, want set and hidden", got)
	}
}

func TestSettingsSecretNeedsASecretName(t *testing.T) {
	_, envFile := useEnvState(t)
	plugins := []contracts.Plugin{{Manifest: contracts.Manifest{
		Kind:   "fixture",
		Config: []contracts.Setting{{Key: "label", Env: "HERRSCHER_FIXTURE_LABEL", Kind: contracts.SettingSecret}},
	}}}
	_, err := runSettingsVerb(t.Context(), t, envFile, "set", plugins, map[string]string{paramSettingsPlugin: "fixture", paramKey: "label", paramValue: settingsSecretValue})
	if !errors.Is(err, errSettingSecretName) {
		t.Fatalf("a secret with a plain name = %v, want errSettingSecretName", err)
	}
	if _, statErr := os.Stat(envFile); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("a refused secret wrote the env file: %v", statErr)
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestSettingsGetHidesAValueNamedLikeASecretEvenWhenItIsText(t *testing.T) {
	_, envFile := useEnvState(t)
	if err := os.WriteFile(envFile, []byte("PROBE_API_KEY=hunter2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	plugins := []contracts.Plugin{{Manifest: contracts.Manifest{
		Kind:   "fixture",
		Config: []contracts.Setting{{Key: "probe", Env: "PROBE_API_KEY"}},
	}}}
	raw, err := runSettingsVerb(t.Context(), t, envFile, "get", plugins, map[string]string{paramSettingsPlugin: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, "hunter2") {
		t.Fatalf("settings get of a text named like a secret printed its value: %s", raw)
	}
}

func TestSettingsSecretClearedLeavesNoTrace(t *testing.T) {
	_, envFile := useEnvState(t)
	if _, err := runSettingsVerb(t.Context(), t, envFile, "set", settingsFixture(), map[string]string{paramSettingsPlugin: "fixture", paramKey: "token", paramValue: settingsSecretValue}); err != nil {
		t.Fatal(err)
	}
	if _, err := runSettingsVerb(t.Context(), t, envFile, "set", settingsFixture(), map[string]string{paramSettingsPlugin: "fixture", paramKey: "token", paramValue: ""}); err != nil {
		t.Fatal(err)
	}
	names, err := vault.EnvNames(t.Context(), vault.DefaultDir())
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(names, "FIXTURE_TOKEN") {
		t.Fatalf("the vault still holds the cleared secret: %v", names)
	}
	if got := settingValueNamed(settingsValuesOf(t, envFile), "token"); got.Set {
		t.Fatalf("a cleared secret reads %+v, want set false", got)
	}
}

func TestSettingsSetRefusesALineBreakNulOrOverlongValue(t *testing.T) {
	_, envFile := useEnvState(t)
	cases := map[string]error{
		"first\nsecond":                     errEnvValue,
		"a\x00b":                            errEnvValue,
		strings.Repeat("x", EnvFileLineMax): errEnvValueTooLong,
	}
	for value, want := range cases {
		_, err := runSettingsVerb(t.Context(), t, envFile, "set", settingsFixture(), map[string]string{paramSettingsPlugin: "fixture", paramKey: "name", paramValue: value})
		if !errors.Is(err, want) {
			t.Fatalf("settings set of a value of %d bytes = %v, want %v", len(value), err, want)
		}
	}
	if _, statErr := os.Stat(envFile); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("a refused value wrote the env file: %v", statErr)
	}
}

func TestSettingsSecretKindWithAPlainNameHidesAHandWrittenValue(t *testing.T) {
	_, envFile := useEnvState(t)
	if err := os.WriteFile(envFile, []byte("HERRSCHER_FIXTURE_PIN=hunter3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	plugins := []contracts.Plugin{{Manifest: contracts.Manifest{
		Kind:   "fixture",
		Config: []contracts.Setting{{Key: "pin", Env: "HERRSCHER_FIXTURE_PIN", Kind: contracts.SettingSecret, Default: "not-shown"}},
	}}}
	raw, err := runSettingsVerb(t.Context(), t, envFile, "get", plugins, map[string]string{paramSettingsPlugin: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, "hunter3") {
		t.Fatalf("settings get printed the hand-written value of a secret kind: %s", raw)
	}
	var values settingsValues
	if err = json.Unmarshal([]byte(raw), &values); err != nil {
		t.Fatalf("settings get replied %q: %v", raw, err)
	}
	if got := settingValueNamed(values, "pin"); !got.Secret || !got.Set || got.Value != "" {
		t.Fatalf("secret kind with a plain name reads %+v, want secret, set and hidden", got)
	}
	described, err := runSettingsVerb(t.Context(), t, envFile, "describe", plugins, map[string]string{paramSettingsPlugin: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(described, "not-shown") || !strings.Contains(described, `"secret":true`) {
		t.Fatalf("describe of a secret kind with a plain name = %s, want secret and no default", described)
	}
}

func TestSettingsSetOfASecretAcceptsALongValueButNotANul(t *testing.T) {
	_, envFile := useEnvState(t)
	long := strings.Repeat("x", EnvFileLineMax)
	if _, err := runSettingsVerb(t.Context(), t, envFile, "set", settingsFixture(), map[string]string{paramSettingsPlugin: "fixture", paramKey: "token", paramValue: long}); err != nil {
		t.Fatalf("settings set of a long secret = %v, want it stored in the vault", err)
	}
	_, err := runSettingsVerb(t.Context(), t, envFile, "set", settingsFixture(), map[string]string{paramSettingsPlugin: "fixture", paramKey: "token", paramValue: "a\x00b"})
	if !errors.Is(err, errEnvValue) {
		t.Fatalf("settings set of a secret with a NUL = %v, want errEnvValue", err)
	}
}

func TestSettingsDescribeRefusesAnUnknownPlugin(t *testing.T) {
	_, envFile := useEnvState(t)
	_, err := runSettingsVerb(t.Context(), t, envFile, "describe", settingsFixture(), map[string]string{paramSettingsPlugin: "nobody"})
	if !errors.Is(err, errSettingsNoPlugin) {
		t.Fatalf("describe of an unknown plugin = %v, want errSettingsNoPlugin", err)
	}
}

func TestSettingsGetRefusesASession(t *testing.T) {
	_, envFile := useEnvState(t)
	ctx := withSessionPrincipal(t.Context(), "session-1")
	_, err := runSettingsVerb(ctx, t, envFile, "get", settingsFixture(), map[string]string{paramSettingsPlugin: "fixture"})
	if !errors.Is(err, errSettingSession) {
		t.Fatalf("a session get = %v, want errSettingSession", err)
	}
}
