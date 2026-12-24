package mcpcmd_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestMCPEnvValuesNeverReachListOrRestartOutput(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("starting\nlast line with "+knownSecret, false)})
	env := `{"TOKEN":"` + knownSecret + `"}`
	if _, err := desk.run(t, "add", args{"name": "docs", "command": "docs-mcp", "env": env}); err != nil {
		t.Fatal(err)
	}
	list, err := desk.run(t, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(list, knownSecret) || !strings.Contains(list, "TOKEN") {
		t.Fatalf("list = %q, want the variable name and never its value", list)
	}
	restarted, err := desk.run(t, "restart", args{"name": "docs"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(restarted, knownSecret) {
		t.Fatalf("restart output leaked the value: %q", restarted)
	}
	list, err = desk.run(t, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(list, knownSecret) || !strings.Contains(list, "***") || !strings.Contains(list, "last line with ***") {
		t.Fatalf("journal = %q, want the failure line with the value masked", list)
	}
}

func TestMCPAddKeepsValuesOutOfTheStateFileAndInTheVault(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	path := desk.statePath
	env := `{"TOKEN":"` + knownSecret + `"}`
	if _, err := desk.run(t, "add", args{"name": "docs", "command": "docs-mcp", "env": env}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), knownSecret) {
		t.Fatalf("state.json holds the value: %s", raw)
	}
	if got := desk.secretOf(t, "docs", "TOKEN"); got != knownSecret {
		t.Fatalf("the vault must give the value back, got %v", got)
	}
}

func TestMCPImportKeepsEnvValuesOutOfItsOutputAndStateFile(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	path := desk.statePath
	file := filepath.Join(t.TempDir(), "mcp.json")
	body := `{"mcpServers":{"docs":{"command":"docs-mcp","env":{"TOKEN":"` + knownSecret + `"}}}}`
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := desk.run(t, "import", args{"from": file})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, knownSecret) {
		t.Fatalf("import output leaked the value: %q", out)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), knownSecret) {
		t.Fatalf("state.json holds the imported value: %s", raw)
	}
	if got := desk.secretOf(t, "docs", "TOKEN"); got != knownSecret {
		t.Fatalf("the imported server must keep its value in the vault, got %v", got)
	}
}

func TestMCPAddRefusesAnUnsupportedTransportWithATypedError(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	_, err := desk.run(t, "add", args{"name": "ws", "url": "wss://x", "transport": "websocket"})
	if err == nil || !strings.Contains(err.Error(), "websocket") {
		t.Fatalf("add with websocket transport = %v, want a refusal naming the transport", err)
	}
	if len(store.SnapshotMCPServers()) != 0 {
		t.Fatal("a refused server must not be registered")
	}
}

func TestMCPCommandsRefuseUnknownAndDuplicateNames(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	if _, err := desk.run(t, "remove", args{"name": "ghost"}); err == nil {
		t.Fatal("remove of an unknown server must fail")
	}
	if _, err := desk.run(t, "restart", args{"name": "ghost"}); err == nil {
		t.Fatal("restart of an unknown server must fail")
	}
	docs := args{"name": "docs", "command": "docs-mcp"}
	if _, err := desk.run(t, "add", docs); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.run(t, "add", docs); err == nil {
		t.Fatal("a second add of the same name must fail")
	}
}

func TestMCPRestartMarksAConnectedServer(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", true)})
	store := desk.store
	if _, err := desk.run(t, "add", args{"name": "docs", "command": "docs-mcp"}); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.run(t, "restart", args{"name": "docs"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.FindMCPServer("docs"); got.Status != mcp.StatusConnected || got.Cause != "" || got.Journal != "" {
		t.Fatalf("server = %+v, want connected with no failure left over", got)
	}
}

func TestMCPAddRefusesInvalidServerNames(t *testing.T) {
	cases := map[string]string{
		"dot in the name":   "my.server",
		"space in the name": "my server",
		"leading dash":      "-docs",
		"slash in the name": "a/b",
		"too long":          strings.Repeat("a", 33),
		"non ascii letters": "docs-é",
	}
	for label, name := range cases {
		t.Run(label, func(t *testing.T) {
			desk := newDesk(t, setup{probe: answering("", false)})
			store := desk.store
			_, err := desk.run(t, "add", args{"name": name, "command": "docs-mcp"})
			if err == nil {
				t.Fatalf("add of %q must be refused", name)
			}
			if len(store.SnapshotMCPServers()) != 0 {
				t.Fatalf("a refused name %q must not be registered", name)
			}
		})
	}
}

func TestMCPAddRefusesEachBadEnvironmentName(t *testing.T) {
	named := func(key string) clitext.Params {
		return clitext.Params{clitext.ParamServer: "docs", clitext.ParamKey: key}
	}
	unnamed := clitext.Params{clitext.ParamServer: "docs"}
	cases := map[string]struct {
		env    string
		key    clitext.Key
		params clitext.Params
	}{
		"empty name":      {`{"":"value-value"}`, clitext.MCPErrEnvEmpty, unnamed},
		"equal sign":      {`{"A=B":"value-value"}`, clitext.MCPErrEnvEquals, named("A=B")},
		"NUL in the name": {`{"A\u0000B":"value-value"}`, clitext.MCPErrEnvNUL, unnamed},
		"line break":      {`{"A\nB":"value-value"}`, clitext.MCPErrEnvNewline, named(`A\nB`)},
		"space":           {`{"A B":"value-value"}`, clitext.MCPErrEnvVault, named("A B")},
	}
	for label, tc := range cases {
		t.Run(label, func(t *testing.T) {
			desk := newDesk(t, setup{probe: answering("", false)})
			store := desk.store
			_, err := desk.run(t, "add", args{"name": "docs", "command": "docs-mcp", "env": tc.env})
			want, textErr := clitext.NewMessages().Text(i18n.English, tc.key, tc.params)
			if textErr != nil {
				t.Fatalf("Text(%s): %v", tc.key, textErr)
			}
			if err == nil || err.Error() != want {
				t.Fatalf("add with environment %s = %v, want %q", tc.env, err, want)
			}
			if len(store.SnapshotMCPServers()) != 0 {
				t.Fatal("a refused environment must not register the server")
			}
		})
	}
}

func TestMCPAddRefusesASecretShorterThanFourCharacters(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	_, err := desk.run(t, "add", args{"name": "docs", "command": "docs-mcp", "env": `{"TOKEN":"abc"}`})
	if err == nil || !strings.Contains(err.Error(), "TOKEN") {
		t.Fatalf("add with a 3-character secret = %v, want a refusal naming the variable", err)
	}
	if len(store.SnapshotMCPServers()) != 0 {
		t.Fatal("a refused secret must not register the server")
	}
}

func TestMCPAddAndImportRefuseANULByteInAValue(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", true)})
	store := desk.store
	_, err := desk.run(t, "add", args{"name": "docs", "command": "docs-bin", "env": `{"TOKEN":"abc\u0000def1"}`})
	if err == nil || !strings.Contains(err.Error(), "TOKEN") {
		t.Fatalf("add with a NUL byte in a value = %v, want a refusal naming the variable", err)
	}
	path := filepath.Join(t.TempDir(), "mcp.json")
	if werr := os.WriteFile(path, []byte(`{"mcpServers":{"docs":{"command":"docs-bin","env":{"TOKEN":"abc\u0000def1"}}}}`), 0o600); werr != nil {
		t.Fatal(werr)
	}
	if _, err := desk.run(t, "import", args{"from": path}); err == nil {
		t.Fatal("import of a value with a NUL byte was accepted")
	}
	if len(store.SnapshotMCPServers()) != 0 {
		t.Fatal("a refused NUL byte must not register a server")
	}
}

func TestMCPImportRefusesATargetThatDoesNotMatchItsTransport(t *testing.T) {
	cases := map[string]string{
		"http with a command": `{"mcpServers":{"docs":{"type":"http","command":"docs-bin","url":"https://mcp.example.test"}}}`,
		"http without a URL":  `{"mcpServers":{"docs":{"type":"http"}}}`,
	}
	for label, body := range cases {
		t.Run(label, func(t *testing.T) {
			desk := newDesk(t, setup{probe: answering("", false)})
			store := desk.store
			path := filepath.Join(t.TempDir(), "mcp.json")
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := desk.run(t, "import", args{"from": path}); err == nil {
				t.Fatalf("import of %s must be refused", body)
			}
			if len(store.SnapshotMCPServers()) != 0 {
				t.Fatal("a refused target must register nothing")
			}
		})
	}
}

func TestMCPRemoveKeepsTheVaultWhenTheRegistryCannotSave(t *testing.T) {
	saving := true
	errSave := errors.New("save refused")
	store := state.NewStateWith(filepath.Join(t.TempDir(), "state.json"), func(name string, data []byte, perm os.FileMode) error {
		if !saving {
			return errSave
		}
		return os.WriteFile(name, data, perm)
	})
	desk := newDesk(t, setup{probe: answering("", true), store: store})
	if _, err := desk.run(t, "add", args{"name": "docs", "command": "docs-bin", "env": `{"TOKEN":"` + knownSecret + `"}`}); err != nil {
		t.Fatal(err)
	}
	saving = false
	if _, err := desk.run(t, "remove", args{"name": "docs"}); err == nil {
		t.Fatal("remove with a failing registry save must fail")
	}
	if got := desk.secretOf(t, "docs", "TOKEN"); got != knownSecret {
		t.Fatalf("the vault lost the value of a server the registry still holds: %v", got)
	}
}

func TestMCPRemoveForgetsTheVaultEntries(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	if _, err := desk.run(t, "add", args{"name": "docs", "command": "docs-mcp", "env": `{"TOKEN":"` + knownSecret + `"}`}); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.run(t, "remove", args{"name": "docs"}); err != nil {
		t.Fatal(err)
	}
	if len(store.SnapshotMCPServers()) != 0 {
		t.Fatal("remove must drop the server from the registry")
	}
	if got := desk.secretOf(t, "docs", "TOKEN"); got != "" {
		t.Fatal("remove must leave no value of the server in the vault")
	}
}

func TestMCPRemoveErasesTheVaultEntriesOfAServerTheRegistryNoLongerHolds(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	if _, err := desk.run(t, "add", args{"name": "docs", "command": "docs-mcp", "env": `{"TOKEN":"` + knownSecret + `"}`}); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.run(t, "add", args{"name": "notes", "command": "notes-mcp", "env": `{"KEY":"other-secret-406-value"}`}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RemoveMCPServer("docs"); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.run(t, "remove", args{"name": "docs"}); err != nil {
		t.Fatalf("remove of a server the registry no longer holds, with its vault entry left: %v", err)
	}
	if got := desk.secretOf(t, "docs", "TOKEN"); got != "" {
		t.Fatal("remove must erase the vault entry of the server the registry no longer holds")
	}
	if got := desk.secretOf(t, "notes", "KEY"); got != "other-secret-406-value" {
		t.Fatalf("the vault entry of notes after the remove of docs = %q, want it kept", got)
	}
}

func TestMCPRemoveRetriedAfterTheVaultFailedErasesTheEntries(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	if _, err := desk.run(t, "add", args{"name": "docs", "command": "docs-mcp", "env": `{"TOKEN":"` + knownSecret + `"}`}); err != nil {
		t.Fatal(err)
	}
	vaultFile := filepath.Join(desk.vaultDir, "vault.json")
	intact, err := os.ReadFile(vaultFile)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(vaultFile, []byte("not a vault"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = desk.run(t, "remove", args{"name": "docs"})
	if err == nil || !strings.Contains(err.Error(), "mcp remove docs") {
		t.Fatalf("remove with the vault unreadable = %v, want a refusal that asks to run mcp remove docs again", err)
	}
	if len(store.SnapshotMCPServers()) != 0 {
		t.Fatal("the registry drops the server before the vault, so the failed remove leaves it out of the registry")
	}
	if err := os.WriteFile(vaultFile, intact, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.run(t, "remove", args{"name": "docs"}); err != nil {
		t.Fatalf("the retry of remove must succeed once it erases the entries: %v", err)
	}
	if got := desk.secretOf(t, "docs", "TOKEN"); got != "" {
		t.Fatal("the retry must leave no vault entry of the server")
	}
}

func TestMCPRemoveOfAnUnknownServerIsRefusedWhenNeitherTheRegistryNorTheVaultHoldsIt(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	if _, err := desk.run(t, "add", args{"name": "notes", "command": "notes-mcp", "env": `{"KEY":"other-secret-406-value"}`}); err != nil {
		t.Fatal(err)
	}
	_, err := desk.run(t, "remove", args{"name": "ghost"})
	if !errors.Is(err, mcp.ErrUnknownServer) {
		t.Fatalf("remove of a name the registry and the vault do not hold = %v, want an unknown server", err)
	}
}

func TestMCPDisableKeepsTheServerOutOfListedAsDisabled(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	if _, err := desk.run(t, "add", args{"name": "docs", "command": "docs-mcp"}); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.run(t, "disable", args{"name": "docs"}); err != nil {
		t.Fatal(err)
	}
	list, err := desk.run(t, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(list, "disabled") {
		t.Fatalf("list = %q, want the server shown as disabled", list)
	}
	if got, _ := store.FindMCPServer("docs"); got.Status != mcp.StatusDisabled {
		t.Fatalf("status = %q, want disabled", got.Status)
	}
	if _, err := desk.run(t, "restart", args{"name": "docs"}); err == nil {
		t.Fatal("restart of a disabled server must be refused")
	}
	if _, err := desk.run(t, "enable", args{"name": "docs"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.FindMCPServer("docs"); got.Status != mcp.StatusPending {
		t.Fatalf("status after enable = %q, want pending", got.Status)
	}
}

func TestMCPEnableAndDisableRefuseUnknownNames(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	for _, verb := range []string{"enable", "disable"} {
		if _, err := desk.run(t, verb, args{"name": "ghost"}); err == nil {
			t.Fatalf("%s of an unknown server must fail", verb)
		}
	}
}

func TestMCPListShowsTheTargetAndTheOrigin(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	if _, err := desk.run(t, "add", args{"name": "docs", "command": "docs-mcp", "args": `["--read","--root","/srv"]`}); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.run(t, "add", args{"name": "web", "url": "https://mcp.example.test/sse"}); err != nil {
		t.Fatal(err)
	}
	list, err := desk.run(t, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"docs-mcp --read --root /srv", "https://mcp.example.test/sse", "added by hand"} {
		if !strings.Contains(list, want) {
			t.Fatalf("list = %q, want %q", list, want)
		}
	}
}

func TestMCPListNamesTheImportedFile(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	file := filepath.Join(t.TempDir(), "banyan.json")
	if err := os.WriteFile(file, []byte(`{"mcpServers":{"docs":{"command":"docs-mcp"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.run(t, "import", args{"from": file}); err != nil {
		t.Fatal(err)
	}
	list, err := desk.run(t, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(list, "imported from "+file) {
		t.Fatalf("list = %q, want the origin file", list)
	}
}

func TestMCPImportRefusesANonRegularFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("device files and fifos are unix only")
	}
	desk := newDesk(t, setup{probe: answering("", false)})
	_, err := desk.run(t, "import", args{"from": "/dev/zero"})
	if err == nil || !strings.Contains(err.Error(), "/dev/zero") {
		t.Fatalf("import of /dev/zero = %v, want a refusal naming the file", err)
	}
}

func TestMCPImportRefusesAFileOverTheSizeLimit(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	file := filepath.Join(t.TempDir(), "big.json")
	if err := os.WriteFile(file, []byte(strings.Repeat(" ", importLimit+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := desk.run(t, "import", args{"from": file})
	if err == nil || !strings.Contains(err.Error(), "1 MiB") {
		t.Fatalf("import of an oversized file = %v, want a refusal naming the limit", err)
	}
	if len(store.SnapshotMCPServers()) != 0 {
		t.Fatal("an oversized file must register nothing")
	}
}

func TestMCPImportAcceptsAFileAtTheSizeLimit(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	body := `{"mcpServers":{"docs":{"command":"docs-mcp"}}}`
	padding := strings.Repeat(" ", importLimit-len(body))
	file := filepath.Join(t.TempDir(), "exact.json")
	if err := os.WriteFile(file, []byte(body+padding), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.run(t, "import", args{"from": file}); err != nil {
		t.Fatalf("a file of exactly 1 MiB must be read: %v", err)
	}
}

func TestMCPImportRefusesInvalidNamesAndEnvKeys(t *testing.T) {
	cases := map[string]string{
		"invalid server name":   `{"mcpServers":{"my.server":{"command":"docs-mcp"}}}`,
		"equal sign in env key": `{"mcpServers":{"docs":{"command":"docs-mcp","env":{"A=B":"` + knownSecret + `"}}}}`,
		"short env value":       `{"mcpServers":{"docs":{"command":"docs-mcp","env":{"TOKEN":"abc"}}}}`,
	}
	for label, body := range cases {
		t.Run(label, func(t *testing.T) {
			desk := newDesk(t, setup{probe: answering("", false)})
			store := desk.store
			file := filepath.Join(t.TempDir(), "mcp.json")
			if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := desk.run(t, "import", args{"from": file}); err == nil {
				t.Fatalf("import of %s must be refused", body)
			}
			if len(store.SnapshotMCPServers()) != 0 {
				t.Fatal("a refused import must register nothing")
			}
		})
	}
}

func TestMCPAddLocalizesAnEnvSyntaxErrorWithoutEchoingIt(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	_, err := desk.run(t, "add", args{"name": "docs", "command": "docs-mcp", "env": `{"TOKEN":"s3cr3tvalue"}Q`})
	if err == nil {
		t.Fatal("add with an --env that does not decode was accepted")
	}
	for _, marker := range []string{"TOKEN", "s3cr3tvalue"} {
		if strings.Contains(err.Error(), marker) {
			t.Fatalf("the --env error quotes %q from the input: %v", marker, err)
		}
	}
	if strings.Contains(err.Error(), "invalid JSON payload") {
		t.Fatalf("the --env error is the developer text, not the catalog message: %v", err)
	}
	if !strings.Contains(err.Error(), "byte") && !strings.Contains(err.Error(), "octet") {
		t.Fatalf("the --env error does not name the byte it broke at: %v", err)
	}
	if len(store.SnapshotMCPServers()) != 0 {
		t.Fatal("a malformed --env must not register the server")
	}
}

func TestMCPRemoveRefusesANameThatReachesAnotherServersSecret(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	if _, err := desk.run(t, "add", args{"name": "a", "command": "a-mcp", "env": `{"b.TOKEN":"` + knownSecret + `"}`}); err != nil {
		t.Fatal(err)
	}
	_, err := desk.run(t, "remove", args{"name": "a.b"})
	if _, ok := errors.AsType[*mcp.InvalidNameError](err); !ok || !strings.Contains(err.Error(), "server name a.b is not valid") {
		t.Fatalf("remove of a.b = %v, want the invalid name refusal", err)
	}
	if _, ok := store.FindMCPServer("a"); !ok {
		t.Fatal("the refused remove dropped server a from the registry")
	}
	if got := desk.secretOf(t, "a", "b.TOKEN"); got != knownSecret {
		t.Fatalf("the secret of server a after the refused remove = %q, want it kept", got)
	}
}
