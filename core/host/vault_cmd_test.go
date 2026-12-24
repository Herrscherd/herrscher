package host

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
	"github.com/zalando/go-keyring"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/vault"
)

const verbSentinel = "sk-verb-sentinel-9d2b6f11-never-print"

func vaultRegistry(t *testing.T, stdin string) *cli.Registry {
	t.Helper()
	english := func() i18n.Language { return i18n.English }
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountVaultFamily(reg, clitext.NewMessages(), english, secretSource{in: strings.NewReader(stdin), prompt: io.Discard}); err != nil {
		t.Fatalf("mountVaultFamily: %v", err)
	}
	return reg
}

func runVaultVerb(t *testing.T, stdin, verb string, args map[string]string) (string, error) {
	t.Helper()
	result, err := vaultRegistry(t, stdin).Run(t.Context(), []string{nsVault, verb}, contracts.Input{Args: args})
	if err != nil {
		return "", err
	}
	text, ok := renderedOK(result, false)
	if !ok {
		t.Fatalf("vault %s replied %T, want a string", verb, result.Data())
	}
	return text, nil
}

func useVaultState(t *testing.T) {
	t.Helper()
	keyring.MockInit()
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
}

func TestVaultSetTakesTheSecretFromStdin(t *testing.T) {
	useVaultState(t)
	reply, err := runVaultVerb(t, verbSentinel+"\n", "set", map[string]string{paramName: "arbor-main"})
	if err != nil {
		t.Fatalf("vault set: %v", err)
	}
	if !strings.Contains(reply, "arbor-main") {
		t.Fatalf("reply %q does not name the entry", reply)
	}
	opened, err := vault.Open(t.Context(), vault.DefaultDir())
	if err != nil {
		t.Fatal(err)
	}
	got, err := opened.Value("arbor-main")
	if err != nil || got != verbSentinel {
		t.Fatalf("stored value = %q, %v; want the stdin secret without its newline", got, err)
	}
}

func TestVaultSetRefusesABlankStdin(t *testing.T) {
	useVaultState(t)
	_, err := runVaultVerb(t, " \n", "set", map[string]string{paramName: "arbor-main"})
	if !errors.Is(err, vault.ErrEmptySecret) {
		t.Fatalf("vault set with a blank stdin: %v, want ErrEmptySecret", err)
	}
}

func TestVaultSetDeclaresNoValueParameter(t *testing.T) {
	leaves := vaultRegistry(t, "").Index().Leaves()
	for index := range leaves {
		leaf := &leaves[index]
		if key := leaf.Path; len(key) != 2 || key[1] != "set" {
			continue
		}
		for _, param := range leaf.Params {
			if param.Name == "value" {
				t.Fatal("vault set takes the secret as a parameter, so it would travel on the command line")
			}
		}
		return
	}
	t.Fatal("no vault set verb")
}

func vaultHub(t *testing.T, stdin string) (*hub, *[]contracts.Event) {
	t.Helper()
	h := newTestHub(t)
	h.reg = vaultRegistry(t, stdin)
	var events []contracts.Event
	h.eventPublisher = func(_ string, event contracts.Event) {
		events = append(events, event)
	}
	return h, &events
}

func TestVaultVerbsNeverPrintTheSecret(t *testing.T) {
	useVaultState(t)
	h, events := vaultHub(t, verbSentinel)
	var outputs []string
	run := func(args ...string) {
		reply, err := dispatchText(WithLocalOperator(t.Context()), h, args)
		if err != nil {
			outputs = append(outputs, err.Error())
		} else {
			outputs = append(outputs, reply)
		}
		if len(*events) != 0 {
			t.Fatalf("vault %s emitted %d event(s), want none: a new event on a vault verb must first be proven to hold no secret before this assertion changes", args[1], len(*events))
		}
	}
	run("vault", "set", "--name", "arbor-main")
	run("vault", "list")
	run("vault", "rotate")
	run("vault", "list")
	run("vault", "rm", "--name", "arbor-main")
	run("vault", "list")
	run("vault", "set", "--name", "arbor-main")
	run("vault", "export", "--to", postQuantumRecipient(t))
	run("vault", "rm", "--name", "arbor-main")
	for index, output := range outputs {
		if strings.Contains(output, verbSentinel) {
			t.Fatalf("vault output %d holds the secret: %s", index, output)
		}
	}
	if outputs[0] == "" || !strings.Contains(outputs[0], "arbor-main") {
		t.Fatalf("vault set through the dispatcher replied %q, want the entry name", outputs[0])
	}
}

func postQuantumRecipient(t *testing.T) string {
	t.Helper()
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	return identity.Recipient().String()
}

func TestVaultExportReturnsTheArmoredExportAndWritesNoFile(t *testing.T) {
	useVaultState(t)
	if _, err := runVaultVerb(t, verbSentinel, "set", map[string]string{paramName: "arbor-main"}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Chdir(dir)
	reply, err := runVaultVerb(t, "", VaultVerbExport, map[string]string{VaultParamTo: postQuantumRecipient(t)})
	if err != nil {
		t.Fatalf("vault export: %v", err)
	}
	if !strings.HasPrefix(reply, "-----BEGIN AGE ENCRYPTED FILE-----") {
		t.Fatalf("export reply is not an armored age file: %.60q", reply)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("the daemon wrote %d file(s) in the working directory", len(entries))
	}
}

func TestVaultExportChecksTheRecipientBeforeOpeningTheVault(t *testing.T) {
	useVaultState(t)
	if _, err := runVaultVerb(t, verbSentinel, "set", map[string]string{paramName: "arbor-main"}); err != nil {
		t.Fatal(err)
	}
	keyring.MockInit()
	_, err := runVaultVerb(t, "", VaultVerbExport, map[string]string{VaultParamTo: classicRecipient})
	if !errors.Is(err, vault.ErrNotPostQuantum) {
		t.Fatalf("export to a classic recipient on an absent vault: %v, want ErrNotPostQuantum", err)
	}
}

func TestExportArmoredRefusesAVaultPastTheBound(t *testing.T) {
	useVaultState(t)
	if _, err := runVaultVerb(t, verbSentinel, "set", map[string]string{paramName: "arbor-main"}); err != nil {
		t.Fatal(err)
	}
	opened, err := vault.Open(t.Context(), vault.DefaultDir())
	if err != nil {
		t.Fatal(err)
	}
	recipient, err := vault.ParseExportRecipient(postQuantumRecipient(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, boundErr := exportArmored(opened, recipient, 64); !errors.Is(boundErr, vault.ErrExportTooLarge) {
		t.Fatalf("export past a 64-byte bound: %v, want ErrExportTooLarge", boundErr)
	}
	reply, err := exportArmored(opened, recipient, maxExportBytes)
	if err != nil || reply == "" {
		t.Fatalf("export within the bound = %d bytes, %v", len(reply), err)
	}
}

func TestVaultListNamesWhereTheKeyIs(t *testing.T) {
	useVaultState(t)
	if _, err := runVaultVerb(t, verbSentinel, "set", map[string]string{paramName: "arbor-main"}); err != nil {
		t.Fatal(err)
	}
	account := vaultKeyAccount(t)
	listing, err := runVaultVerb(t, "", "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(listing, "system keyring, account "+account) {
		t.Fatalf("list %q does not name the keyring account %s", listing, account)
	}
	if err = keyring.Delete("herrscher", account); err != nil {
		t.Fatal(err)
	}
	_, err = runVaultVerb(t, "", "list", nil)
	if !errors.Is(err, vault.ErrKeyAbsent) {
		t.Fatalf("list without its key: %v, want ErrKeyAbsent", err)
	}
	if !strings.Contains(err.Error(), "under account "+account) {
		t.Fatalf("missing-key message %q does not name the account it was expected in", err)
	}
}

func TestVaultListNamesTheKeyFileWhenNoKeyringAnswers(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	if _, err := runVaultVerb(t, verbSentinel, "set", map[string]string{paramName: "arbor-main"}); err != nil {
		t.Fatal(err)
	}
	listing, err := runVaultVerb(t, "", "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(vault.DefaultDir(), "vault.key")
	if !strings.Contains(listing, keyFile) {
		t.Fatalf("list %q does not name the key file %s", listing, keyFile)
	}
	if !strings.Contains(listing, "no system keyring answered") {
		t.Fatalf("list %q does not say why the key file holds the key", listing)
	}
}

func TestVaultListLeavesAbandonedStagingInPlace(t *testing.T) {
	useVaultState(t)
	if _, err := runVaultVerb(t, verbSentinel, "set", map[string]string{paramName: "arbor-main"}); err != nil {
		t.Fatal(err)
	}
	staged := filepath.Join(vault.DefaultDir(), ".vault.json.4242")
	if err := os.WriteFile(staged, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	abandoned := time.Now().Add(-time.Hour)
	if err := os.Chtimes(staged, abandoned, abandoned); err != nil {
		t.Fatal(err)
	}
	if _, err := runVaultVerb(t, "", "list", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(staged); err != nil {
		t.Fatalf("vault list removed the abandoned staging file: %v", err)
	}
}

func TestVaultRemoveSaysWhereTheKeyIs(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	if _, err := runVaultVerb(t, verbSentinel, "set", map[string]string{paramName: "arbor-main"}); err != nil {
		t.Fatal(err)
	}
	reply, err := runVaultVerb(t, "", "rm", map[string]string{paramName: "arbor-main"})
	if err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(vault.DefaultDir(), "vault.key")
	if !strings.Contains(reply, keyFile) || !strings.Contains(reply, "no system keyring answered") {
		t.Fatalf("rm reply %q does not say where the key is", reply)
	}
}

func TestVaultReplySaysWhyTheKeyWentToTheKeyFile(t *testing.T) {
	home := vault.KeyHome{Path: "/state/vault.key", Fallback: fmt.Errorf("keyring: %w", vault.ErrKeyringTimeout)}
	english, err := vaultReply(clitext.NewMessages(), i18n.English, clitext.HostVaultRotate, nil, home)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(english, "did not answer in time") || !strings.Contains(english, "/state/vault.key") {
		t.Fatalf("english reply %q does not say why the key file holds the key", english)
	}
	french, err := vaultReply(clitext.NewMessages(), i18n.French, clitext.HostVaultRotate, nil, home)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(french, "n'a pas répondu à temps") {
		t.Fatalf("french reply %q does not say why the key file holds the key", french)
	}
	unavailable := vault.KeyHome{Path: "/state/vault.key", Fallback: errors.New("no dbus")}
	reason, err := vaultReply(clitext.NewMessages(), i18n.English, clitext.HostVaultRotate, nil, unavailable)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reason, "no system keyring answered") {
		t.Fatalf("unavailable keyring reply %q does not say why", reason)
	}
}

func TestReadBoundedLineStopsAtTheLimit(t *testing.T) {
	got, err := readBoundedLine(strings.NewReader("sk-short\rignored"), 64)
	if err != nil || string(got) != "sk-short" {
		t.Fatalf("readBoundedLine = %q, %v; want the line before the carriage return", got, err)
	}
	if _, err = readBoundedLine(strings.NewReader(strings.Repeat("a", 65)+"\n"), 64); !errors.Is(err, bufio.ErrTooLong) {
		t.Fatalf("readBoundedLine over the limit: %v, want bufio.ErrTooLong", err)
	}
	exact, err := readBoundedLine(strings.NewReader(strings.Repeat("b", 64)+"\n"), 64)
	if err != nil || len(exact) != 64 {
		t.Fatalf("readBoundedLine at the limit = %d bytes, %v; want 64 bytes", len(exact), err)
	}
}

func TestVaultSetStopsAtTheFirstLineBreak(t *testing.T) {
	useVaultState(t)
	if _, err := runVaultVerb(t, "a\nb", "set", map[string]string{paramName: "arbor-main"}); err != nil {
		t.Fatalf("vault set from a piped multi-line value: %v", err)
	}
	opened, err := vault.Open(t.Context(), vault.DefaultDir())
	if err != nil {
		t.Fatal(err)
	}
	if got, err := opened.Value("arbor-main"); err != nil || got != "a" {
		t.Fatalf("stored value = %q, %v; want the first line only", got, err)
	}
}

func TestVaultKeyAbsentSaysWhyTheKeyringWasNotRead(t *testing.T) {
	absent := vault.KeyAbsentError{Home: vault.KeyHome{Path: "/state/vault.key", Fallback: fmt.Errorf("keyring: %w", vault.ErrKeyringTimeout)}}
	err := vaultFailure(clitext.NewMessages(), i18n.English, absent)
	if !errors.Is(err, vault.ErrKeyAbsent) {
		t.Fatalf("vaultFailure lost ErrKeyAbsent: %v", err)
	}
	if !strings.Contains(err.Error(), "/state/vault.key") || !strings.Contains(err.Error(), "did not answer in time") {
		t.Fatalf("message %q does not say the keyring did not answer", err)
	}
}

func TestVaultReplySaysTheKeyringHeldAnUnreadableKey(t *testing.T) {
	home := vault.KeyHome{Path: "/state/vault.key", Fallback: fmt.Errorf("keyring: %w", vault.ErrKeyEncoding)}
	english, err := vaultReply(clitext.NewMessages(), i18n.English, clitext.HostVaultRotate, nil, home)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(english, "holds an unreadable key") {
		t.Fatalf("english reply %q does not say the keyring held an unreadable key", english)
	}
	french, err := vaultReply(clitext.NewMessages(), i18n.French, clitext.HostVaultRotate, nil, home)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(french, "clé illisible") {
		t.Fatalf("french reply %q does not say the keyring held an unreadable key", french)
	}
}

func TestReadBoundedLineStopsOnCtrlC(t *testing.T) {
	if _, err := readBoundedLine(strings.NewReader("sk"+string(rune(ctrlC))), 64); !errors.Is(err, context.Canceled) {
		t.Fatalf("readBoundedLine on Ctrl+C: %v, want context.Canceled", err)
	}
}

func TestVaultKeysRenderInFrench(t *testing.T) {
	err := fmt.Errorf("keys.providers.arbor: %w", config.ErrKeysVaultName)
	french := localizeHostError(clitext.NewMessages(), clitext.NewMessages(), i18n.French, err)
	if !strings.Contains(french.Error(), "lettre ou un chiffre") || !errors.Is(french, config.ErrKeysVaultName) {
		t.Fatalf("french = %q, want the localized vault name rule with its sentinel", french.Error())
	}
	missing := fmt.Errorf("keys.providers.arbor: %w", keyproxy.ErrKeyVault)
	if got := localizeHostError(clitext.NewMessages(), clitext.NewMessages(), i18n.French, missing).Error(); !strings.Contains(got, "aucun coffre n'est ouvert") {
		t.Fatalf("french = %q, want the localized missing vault", got)
	}
	if got := localizeHostError(clitext.NewMessages(), clitext.NewMessages(), i18n.English, missing).Error(); got != missing.Error() {
		t.Fatalf("english = %q, want %q", got, missing.Error())
	}
}

func TestVaultKeyAbsentAdvisesRestoringTheKey(t *testing.T) {
	useVaultState(t)
	if _, err := runVaultVerb(t, verbSentinel, "set", map[string]string{paramName: "arbor-main"}); err != nil {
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
	opened, err := vault.Open(t.Context(), vault.DefaultDir())
	if err != nil {
		t.Fatal(err)
	}
	return opened.Home().Account
}

func TestVaultSetRefusesAnOversizedSecret(t *testing.T) {
	useVaultState(t)
	_, err := runVaultVerb(t, strings.Repeat("a", maxSecretBytes+1), "set", map[string]string{paramName: "arbor-main"})
	if err == nil {
		t.Fatal("vault set accepted a secret larger than the limit")
	}
	if _, statErr := os.Stat(filepath.Join(vault.DefaultDir(), "vault.json")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("an oversized secret wrote a vault file: %v", statErr)
	}
}

func TestReadBoundedLineDrainsAnOversizedLine(t *testing.T) {
	reader := strings.NewReader(strings.Repeat("a", 65) + "\nNEXT")
	if _, err := readBoundedLine(reader, 64); !errors.Is(err, bufio.ErrTooLong) {
		t.Fatalf("readBoundedLine over the limit: %v, want bufio.ErrTooLong", err)
	}
	rest, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if string(rest) != "NEXT" {
		t.Fatalf("after an oversized line the terminal still holds %q, want the input after its line end", rest)
	}
}

func TestVaultNameMessageSaysTheFirstCharacterIsALetterOrDigit(t *testing.T) {
	useVaultState(t)
	_, err := runVaultVerb(t, verbSentinel, "set", map[string]string{paramName: "-x"})
	if !errors.Is(err, vault.ErrBadName) {
		t.Fatalf("vault set with the name -x: %v, want ErrBadName", err)
	}
	if !strings.Contains(err.Error(), "first a letter or digit") {
		t.Fatalf("name message %q does not say the first character must be a letter or digit", err)
	}
}

func TestVaultListOfAFreshVaultIsEmpty(t *testing.T) {
	useVaultState(t)
	listing, err := runVaultVerb(t, "", "list", nil)
	if err != nil {
		t.Fatalf("vault list on a fresh vault: %v", err)
	}
	if !strings.Contains(listing, "holds no entry") {
		t.Fatalf("vault list on a fresh vault = %q, want the empty listing", listing)
	}
}

func TestVaultRemoveOnAFreshVaultIsNotFound(t *testing.T) {
	useVaultState(t)
	if _, err := runVaultVerb(t, "", "rm", map[string]string{paramName: "x"}); !errors.Is(err, vault.ErrNotFound) {
		t.Fatalf("vault rm x on a fresh vault: %v, want ErrNotFound", err)
	}
}

func TestVaultRotateOnAFreshVaultSaysThereIsNothingToDo(t *testing.T) {
	useVaultState(t)
	_, err := runVaultVerb(t, "", "rotate", nil)
	if !errors.Is(err, vault.ErrNothingToRotate) {
		t.Fatalf("vault rotate on a fresh vault: %v, want ErrNothingToRotate", err)
	}
	if strings.Contains(err.Error(), "key") {
		t.Fatalf("vault rotate on a fresh vault names a key: %q", err)
	}
}

func TestEveryVaultSentinelHasItsText(t *testing.T) {
	sentinels := map[string]error{
		"ErrUnknownVersion":  vault.ErrUnknownVersion,
		"ErrKeyAbsent":       vault.ErrKeyAbsent,
		"ErrKeyringTimeout":  vault.ErrKeyringTimeout,
		"ErrKeyFileOpen":     vault.ErrKeyFileOpen,
		"ErrKeyNotRegular":   vault.ErrKeyNotRegular,
		"ErrKeyLength":       vault.ErrKeyLength,
		"ErrKeyEncoding":     vault.ErrKeyEncoding,
		"ErrLocked":          vault.ErrLocked,
		"ErrEmptySecret":     vault.ErrEmptySecret,
		"ErrNotFound":        vault.ErrNotFound,
		"ErrBadName":         vault.ErrBadName,
		"ErrNothingToRotate": vault.ErrNothingToRotate,
		"ErrWriteInProgress": vault.ErrWriteInProgress,
		"ErrNotPostQuantum":  vault.ErrNotPostQuantum,
		"ErrBadRecipient":    vault.ErrBadRecipient,
		"ErrExportWrite":     vault.ErrExportWrite,
		"ErrExportTooLarge":  vault.ErrExportTooLarge,
		"ErrExportExists":    vault.ErrExportExists,
	}
	exported := exportedVaultSentinels(t)
	if len(exported) != len(sentinels) {
		t.Fatalf("core/vault exports %d sentinels %v, the test lists %d", len(exported), exported, len(sentinels))
	}
	for _, name := range exported {
		sentinel, known := sentinels[name]
		if !known {
			t.Fatalf("core/vault exports %s, which this test does not list", name)
		}
		probe := fmt.Errorf("probe: %w", sentinel)
		french := localizeHostError(clitext.NewMessages(), clitext.NewMessages(), i18n.French, probe)
		if !errors.Is(french, sentinel) {
			t.Fatalf("%s lost its sentinel in French: %v", name, french)
		}
		if strings.Contains(french.Error(), sentinel.Error()) {
			t.Fatalf("%s has no French text: %q", name, french.Error())
		}
		english := localizeHostError(clitext.NewMessages(), clitext.NewMessages(), i18n.English, probe)
		if !strings.Contains(english.Error(), sentinel.Error()) {
			t.Fatalf("%s has no English text: %q", name, english.Error())
		}
	}
}

func exportedVaultSentinels(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("..", "vault", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var names []string
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, exportedErrVars(file)...)
	}
	return names
}

func exportedErrVars(file *ast.File) []string {
	var names []string
	for _, decl := range file.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
			names = append(names, exportedErrNames(gen)...)
		}
	}
	return names
}

func exportedErrNames(gen *ast.GenDecl) []string {
	var names []string
	for _, spec := range gen.Specs {
		valueSpec, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		for _, ident := range valueSpec.Names {
			if ast.IsExported(ident.Name) && strings.HasPrefix(ident.Name, "Err") {
				names = append(names, ident.Name)
			}
		}
	}
	return names
}
