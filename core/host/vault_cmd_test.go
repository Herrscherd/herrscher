package host

import (
	"errors"
	"io"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/vault"
	"github.com/zalando/go-keyring"
)

const verbSentinel = "sk-verb-sentinel-9d2b6f11-never-print"

func vaultVerbsFor(stdin string) []contracts.Cmd {
	english := func() i18n.Language { return i18n.English }
	return vaultVerbs(clitext.NewMessages(), english, secretSource{in: strings.NewReader(stdin), prompt: io.Discard})
}

func runVaultVerb(t *testing.T, stdin, verb string, args map[string]string) (string, error) {
	t.Helper()
	for _, cmd := range vaultVerbsFor(stdin) {
		if cmd.Path[1] != verb {
			continue
		}
		result, err := cmd.Run(t.Context(), contracts.Input{Args: args})
		if err != nil {
			return "", err
		}
		text, _ := result.Data().(string)
		return text, nil
	}
	t.Fatalf("no vault %s verb", verb)
	return "", nil
}

func useVaultState(t *testing.T) {
	t.Helper()
	keyring.MockInit()
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
}

func TestVaultSetTakesTheSecretFromStdin(t *testing.T) {
	useVaultState(t)
	reply, err := runVaultVerb(t, verbSentinel+"\n", "set", map[string]string{paramName: "anthropic-main"})
	if err != nil {
		t.Fatalf("vault set: %v", err)
	}
	if !strings.Contains(reply, "anthropic-main") {
		t.Fatalf("reply %q does not name the entry", reply)
	}
	opened, err := vault.Open(vault.DefaultDir())
	if err != nil {
		t.Fatal(err)
	}
	got, err := opened.Value("anthropic-main")
	if err != nil || got != verbSentinel {
		t.Fatalf("stored value = %q, %v; want the stdin secret without its newline", got, err)
	}
}

func TestVaultSetRefusesABlankStdin(t *testing.T) {
	useVaultState(t)
	_, err := runVaultVerb(t, " \n", "set", map[string]string{paramName: "anthropic-main"})
	if !errors.Is(err, vault.ErrEmptySecret) {
		t.Fatalf("vault set with a blank stdin: %v, want ErrEmptySecret", err)
	}
}

func TestVaultSetDeclaresNoValueParameter(t *testing.T) {
	for _, cmd := range vaultVerbsFor("") {
		if cmd.Path[1] != "set" {
			continue
		}
		for _, param := range cmd.Params {
			if param.Name == "value" {
				t.Fatal("vault set takes the secret as a parameter, so it would travel on the command line")
			}
		}
		return
	}
	t.Fatal("no vault set verb")
}

func TestVaultVerbsNeverPrintTheSecret(t *testing.T) {
	useVaultState(t)
	var outputs []string
	collect := func(reply string, err error) {
		if err != nil {
			outputs = append(outputs, err.Error())
			return
		}
		outputs = append(outputs, reply)
	}
	collect(runVaultVerb(t, verbSentinel, "set", map[string]string{paramName: "anthropic-main"}))
	collect(runVaultVerb(t, "", "list", nil))
	collect(runVaultVerb(t, "", "rotate", nil))
	collect(runVaultVerb(t, "", "list", nil))
	collect(runVaultVerb(t, "", "rm", map[string]string{paramName: "anthropic-main"}))
	collect(runVaultVerb(t, "", "list", nil))
	collect(runVaultVerb(t, "", "rm", map[string]string{paramName: "anthropic-main"}))
	for index, output := range outputs {
		if strings.Contains(output, verbSentinel) {
			t.Fatalf("vault output %d holds the secret: %s", index, output)
		}
	}
}

func TestVaultKeyAbsentAdvisesRestoringTheKey(t *testing.T) {
	useVaultState(t)
	if _, err := runVaultVerb(t, verbSentinel, "set", map[string]string{paramName: "anthropic-main"}); err != nil {
		t.Fatal(err)
	}
	account := vaultKeyAccount(t)
	if err := keyring.Delete("herrscher", account); err != nil {
		t.Fatal(err)
	}
	_, err := runVaultVerb(t, "", "list", nil)
	if !errors.Is(err, vault.ErrKeyAbsent) {
		t.Fatalf("vault list without its key: %v, want ErrKeyAbsent", err)
	}
	if !strings.Contains(err.Error(), "restore the key from your backup") {
		t.Fatalf("message %q does not say to restore the key", err)
	}
	if _, err := runVaultVerb(t, verbSentinel, "set", map[string]string{paramName: "second"}); !errors.Is(err, vault.ErrKeyAbsent) {
		t.Fatalf("vault set on a vault whose key is gone: %v, want ErrKeyAbsent", err)
	}
}

func vaultKeyAccount(t *testing.T) string {
	t.Helper()
	opened, err := vault.Open(vault.DefaultDir())
	if err != nil {
		t.Fatal(err)
	}
	return opened.Home().Account
}

func TestVaultSetRefusesAnOversizedSecret(t *testing.T) {
	useVaultState(t)
	_, err := runVaultVerb(t, strings.Repeat("a", maxSecretBytes+1), "set", map[string]string{paramName: "anthropic-main"})
	if err == nil {
		t.Fatal("vault set accepted a secret larger than the limit")
	}
	if _, openErr := vault.Open(vault.DefaultDir()); !errors.Is(openErr, vault.ErrKeyAbsent) {
		t.Fatalf("an oversized secret created a vault: %v", openErr)
	}
}
