package host

import (
	"errors"
	"os"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestEnvMissingKeyKeepsItsFrenchTextThroughRender(t *testing.T) {
	_, envFile := useEnvState(t)
	_, err := runEnvVerb(t, envFile, "get", map[string]string{paramKey: "HERRSCHER_FOO"})
	messages := clitext.NewMessages()
	localized := localizeHostError(clitext.NewMessages(), messages, i18n.French, err)
	_, rendered := cli.Render(messages, contracts.Result{}, localized, false, i18n.French)
	text, textErr := messages.Text(i18n.French, "cli.host.fault.env_no_such_key", nil)
	if textErr != nil {
		t.Fatal(textErr)
	}
	if rendered == nil || rendered.Error() != text {
		t.Fatalf("fr render of a missing key = %v, want the catalog text %q", rendered, text)
	}
}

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

func TestEnvNoSuchSecretKeepsItsOwnExplanationInEachLanguage(t *testing.T) {
	_, envFile := useEnvState(t)
	if _, err := runEnvVerb(t, envFile, "set", map[string]string{paramKey: "HERRSCHER_OTHER", paramValue: "1"}); err != nil {
		t.Fatal(err)
	}
	messages := clitext.NewMessages()
	for _, verb := range []string{"get", "unset"} {
		_, err := runEnvVerb(t, envFile, verb, map[string]string{paramKey: "GATEWAY_BOT_TOKEN"})
		if _, noticed := errors.AsType[contracts.NoticeError](err); noticed {
			t.Fatalf("env %s of a secret the vault does not hold = %v, want no notice that names a variable", verb, err)
		}
		for lang, want := range map[i18n.Language]string{i18n.French: envSecretCatalogText(t, messages, i18n.French), i18n.English: envSecretCatalogText(t, messages, i18n.English)} {
			if got := localizeHostError(clitext.NewMessages(), messages, lang, err).Error(); got != want {
				t.Fatalf("env %s in %v = %q, want %q", verb, lang, got, want)
			}
		}
	}
}

func envSecretCatalogText(t *testing.T, messages *clitext.Messages, lang i18n.Language) string {
	t.Helper()
	text, err := messages.Text(lang, "cli.host.fault.env_no_such_secret", nil)
	if err != nil {
		t.Fatal(err)
	}
	return text
}
