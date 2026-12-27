package host

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
	"github.com/zalando/go-keyring"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/vault"
	"github.com/Herrscherd/herrscher/core/vault/vaultcmd"
)

const (
	verbSentinel     = "sk-verb-sentinel-9d2b6f11-never-print"
	classicRecipient = "age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p"
)

func useVaultState(t *testing.T) {
	t.Helper()
	keyring.MockInit()
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
}

func postQuantumRecipient(t *testing.T) string {
	t.Helper()
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	return identity.Recipient().String()
}

func vaultHub(t *testing.T, stdin string) (*hub, *[]contracts.Event) {
	t.Helper()
	h := newTestHub(t)
	h.reg = cli.NewRegistry(clitext.NewMessages())
	node, err := vaultcmd.Family(vaultcmd.Needs{
		Messages: clitext.NewMessages(),
		Language: func() i18n.Language { return i18n.English },
		Console:  vaultcmd.Console{In: strings.NewReader(stdin), Prompt: io.Discard},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.reg.MountNative(node); err != nil {
		t.Fatal(err)
	}
	var events []contracts.Event
	h.sessions.notices = noticesHeardBy(func(_ string, event contracts.Event) {
		events = append(events, event)
	})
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

func TestVaultKeysRenderInFrench(t *testing.T) {
	err := fmt.Errorf("keys.providers.arbor: %w", config.ErrKeysVaultName)
	french := LocalizeError(clitext.NewMessages(), i18n.French, err)
	if !strings.Contains(french.Error(), "lettre ou un chiffre") || !errors.Is(french, config.ErrKeysVaultName) {
		t.Fatalf("french = %q, want the localized vault name rule with its sentinel", french.Error())
	}
	missing := fmt.Errorf("keys.providers.arbor: %w", keyproxy.ErrKeyVault)
	if got := LocalizeError(clitext.NewMessages(), i18n.French, missing).Error(); !strings.Contains(got, "aucun coffre n'est ouvert") {
		t.Fatalf("french = %q, want the localized missing vault", got)
	}
	if got := LocalizeError(clitext.NewMessages(), i18n.English, missing).Error(); got != missing.Error() {
		t.Fatalf("english = %q, want %q", got, missing.Error())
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
		"ErrExportOut":       vaultcmd.ErrExportOut,
	}
	exported := exportedVaultSentinels(t)
	if len(exported) != len(sentinels) {
		t.Fatalf("the vault exports %d sentinels %v, the test lists %d", len(exported), exported, len(sentinels))
	}
	for _, name := range exported {
		sentinel, known := sentinels[name]
		if !known {
			t.Fatalf("the vault exports %s, which this test does not list", name)
		}
		probe := fmt.Errorf("probe: %w", sentinel)
		french := LocalizeError(clitext.NewMessages(), i18n.French, probe)
		if !errors.Is(french, sentinel) {
			t.Fatalf("%s lost its sentinel in French: %v", name, french)
		}
		if strings.Contains(french.Error(), sentinel.Error()) {
			t.Fatalf("%s has no French text: %q", name, french.Error())
		}
		english := LocalizeError(clitext.NewMessages(), i18n.English, probe)
		if !strings.Contains(english.Error(), sentinel.Error()) {
			t.Fatalf("%s has no English text: %q", name, english.Error())
		}
	}
}

func exportedVaultSentinels(t *testing.T) []string {
	t.Helper()
	var paths []string
	for _, dir := range []string{filepath.Join("..", "vault"), filepath.Join("..", "vault", "vaultcmd")} {
		found, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, found...)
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
