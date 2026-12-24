package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

const knownMCPSecret = "known-secret-406-value"

func mcpTestRegistry(t *testing.T, probe mcpProbe) (map[string]mountedCommand, *state.State) {
	t.Helper()
	cmds, store, _ := mcpTestRegistryAt(t, probe)
	return cmds, store
}

func mcpTestRegistryAt(t *testing.T, probe mcpProbe) (map[string]mountedCommand, *state.State, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	store := state.NewState(path)
	cmds := mcpRegistryCommands(t, newMCPRegistry(clitext.NewMessages(), func() i18n.Language { return i18n.English }, store, probe, nil, nil, testKeeper(t), nil))
	return cmds, store, path
}

func mcpRegistryCommands(t *testing.T, registry mcpRegistry) map[string]mountedCommand {
	t.Helper()
	unused := func(context.Context, contracts.Input) (contracts.Result, error) {
		t.Error("a registry test ran mcp weight or mcp header")
		return contracts.Result{}, nil
	}
	return mcpFamilyCommands(t, registry, unused, unused)
}

func mcpFamilyCommands(t *testing.T, registry mcpRegistry, weigh, header cli.Runner) map[string]mountedCommand {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountMCPFamily(reg, registry, weigh, header); err != nil {
		t.Fatalf("mountMCPFamily: %v", err)
	}
	return mountedCommandsBy(reg, func(path []string) string { return path[1] })
}

func runMCP(t *testing.T, cmds map[string]mountedCommand, verb string, args map[string]string) (string, error) {
	t.Helper()
	res, err := cmds[verb].Run(context.Background(), contracts.Input{Args: args})
	if err != nil {
		return "", err
	}
	return renderResult(res, false)
}

func fakeProbe(stderr string, measured bool) mcpProbe {
	return func(context.Context, mcp.Server) mcpweight.Result {
		if measured {
			return mcpweight.Result{Name: "docs", Transport: "stdio", Measured: true}
		}
		return mcpweight.Result{Name: "docs", Transport: "stdio", Cause: mcpweight.CauseExited, Stderr: stderr}
	}
}

func noMCPRegistry() agent.MCPSource {
	return func() ([]agent.MCPServer, error) { return nil, nil }
}

func docsEnv(t *testing.T, store *state.State) map[string]string {
	t.Helper()
	record, ok := store.FindMCPServer("docs")
	if !ok {
		t.Fatal(`server "docs" is not registered`)
	}
	server, err := mcpregistry.Resolve(context.Background(), record, mcpregistry.NewKeeper(vault.DefaultDir()))
	if err != nil {
		t.Fatal(err)
	}
	return server.Env
}

func TestMCPEnvValuesNeverReachListOrRestartOutput(t *testing.T) {
	cmds, _ := mcpTestRegistry(t, fakeProbe("starting\nlast line with "+knownMCPSecret, false))
	env := `{"TOKEN":"` + knownMCPSecret + `"}`
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-mcp", paramMCPEnv: env}); err != nil {
		t.Fatal(err)
	}
	list, err := runMCP(t, cmds, verbMCPList, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(list, knownMCPSecret) || !strings.Contains(list, "TOKEN") {
		t.Fatalf("list = %q, want the variable name and never its value", list)
	}
	restarted, err := runMCP(t, cmds, verbMCPRestart, map[string]string{paramName: "docs"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(restarted, knownMCPSecret) {
		t.Fatalf("restart output leaked the value: %q", restarted)
	}
	list, err = runMCP(t, cmds, verbMCPList, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(list, knownMCPSecret) || !strings.Contains(list, "***") || !strings.Contains(list, "last line with ***") {
		t.Fatalf("journal = %q, want the failure line with the value masked", list)
	}
}

func TestMCPAddKeepsValuesOutOfTheStateFileAndInTheVault(t *testing.T) {
	cmds, store, path := mcpTestRegistryAt(t, fakeProbe("", false))
	env := `{"TOKEN":"` + knownMCPSecret + `"}`
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-mcp", paramMCPEnv: env}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), knownMCPSecret) {
		t.Fatalf("state.json holds the value: %s", raw)
	}
	if got := docsEnv(t, store); got["TOKEN"] != knownMCPSecret {
		t.Fatalf("the vault must give the value back, got %v", got)
	}
}

func TestMCPImportKeepsEnvValuesOutOfItsOutputAndStateFile(t *testing.T) {
	cmds, store, path := mcpTestRegistryAt(t, fakeProbe("", false))
	file := filepath.Join(t.TempDir(), "mcp.json")
	body := `{"mcpServers":{"docs":{"command":"docs-mcp","env":{"TOKEN":"` + knownMCPSecret + `"}}}}`
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := runMCP(t, cmds, verbMCPImport, map[string]string{paramMCPFrom: file})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, knownMCPSecret) {
		t.Fatalf("import output leaked the value: %q", out)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), knownMCPSecret) {
		t.Fatalf("state.json holds the imported value: %s", raw)
	}
	if got := docsEnv(t, store); got["TOKEN"] != knownMCPSecret {
		t.Fatalf("the imported server must keep its value in the vault, got %v", got)
	}
}

func TestMCPAddRefusesAnUnsupportedTransportWithATypedError(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	_, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "ws", paramMCPURL: "wss://x", paramMCPTrans: "websocket"})
	if err == nil || !strings.Contains(err.Error(), "websocket") {
		t.Fatalf("add with websocket transport = %v, want a refusal naming the transport", err)
	}
	if len(store.SnapshotMCPServers()) != 0 {
		t.Fatal("a refused server must not be registered")
	}
}

func TestMCPCommandsRefuseUnknownAndDuplicateNames(t *testing.T) {
	cmds, _ := mcpTestRegistry(t, fakeProbe("", false))
	if _, err := runMCP(t, cmds, verbMCPRemove, map[string]string{paramName: "ghost"}); err == nil {
		t.Fatal("remove of an unknown server must fail")
	}
	if _, err := runMCP(t, cmds, verbMCPRestart, map[string]string{paramName: "ghost"}); err == nil {
		t.Fatal("restart of an unknown server must fail")
	}
	args := map[string]string{paramName: "docs", paramMCPCmd: "docs-mcp"}
	if _, err := runMCP(t, cmds, verbMCPAdd, args); err != nil {
		t.Fatal(err)
	}
	if _, err := runMCP(t, cmds, verbMCPAdd, args); err == nil {
		t.Fatal("a second add of the same name must fail")
	}
}

func TestMCPRestartMarksAConnectedServer(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", true))
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-mcp"}); err != nil {
		t.Fatal(err)
	}
	if _, err := runMCP(t, cmds, verbMCPRestart, map[string]string{paramName: "docs"}); err != nil {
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
			cmds, store := mcpTestRegistry(t, fakeProbe("", false))
			_, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: name, paramMCPCmd: "docs-mcp"})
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
		"line break":      {`{"A\nB":"value-value"}`, clitext.MCPErrEnvNewline, named("A\nB")},
		"space":           {`{"A B":"value-value"}`, clitext.MCPErrEnvVault, named("A B")},
	}
	for label, tc := range cases {
		t.Run(label, func(t *testing.T) {
			cmds, store := mcpTestRegistry(t, fakeProbe("", false))
			_, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-mcp", paramMCPEnv: tc.env})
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
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	_, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-mcp", paramMCPEnv: `{"TOKEN":"abc"}`})
	if err == nil || !strings.Contains(err.Error(), "TOKEN") {
		t.Fatalf("add with a 3-character secret = %v, want a refusal naming the variable", err)
	}
	if len(store.SnapshotMCPServers()) != 0 {
		t.Fatal("a refused secret must not register the server")
	}
}

func TestMCPAddAndImportRefuseANULByteInAValue(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", true))
	_, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-bin", paramMCPEnv: `{"TOKEN":"abc\u0000def1"}`})
	if err == nil || !strings.Contains(err.Error(), "TOKEN") {
		t.Fatalf("add with a NUL byte in a value = %v, want a refusal naming the variable", err)
	}
	path := filepath.Join(t.TempDir(), "mcp.json")
	if werr := os.WriteFile(path, []byte(`{"mcpServers":{"docs":{"command":"docs-bin","env":{"TOKEN":"abc\u0000def1"}}}}`), 0o600); werr != nil {
		t.Fatal(werr)
	}
	if _, err := runMCP(t, cmds, verbMCPImport, map[string]string{paramMCPFrom: path}); err == nil {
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
			cmds, store := mcpTestRegistry(t, fakeProbe("", false))
			path := filepath.Join(t.TempDir(), "mcp.json")
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := runMCP(t, cmds, verbMCPImport, map[string]string{paramMCPFrom: path}); err == nil {
				t.Fatalf("import of %s must be refused", body)
			}
			if len(store.SnapshotMCPServers()) != 0 {
				t.Fatal("a refused target must register nothing")
			}
		})
	}
}

func TestMCPRemoveKeepsTheVaultWhenTheRegistryCannotSave(t *testing.T) {
	useVaultState(t)
	saving := true
	errSave := errors.New("save refused")
	store := state.NewStateWith(filepath.Join(t.TempDir(), "state.json"), func(name string, data []byte, perm os.FileMode) error {
		if !saving {
			return errSave
		}
		return os.WriteFile(name, data, perm)
	})
	cmds := mcpRegistryCommands(t, newMCPRegistry(clitext.NewMessages(), func() i18n.Language { return i18n.English }, store, fakeProbe("", true), nil, nil, testKeeper(t), nil))
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-bin", paramMCPEnv: `{"TOKEN":"` + knownMCPSecret + `"}`}); err != nil {
		t.Fatal(err)
	}
	saving = false
	if _, err := runMCP(t, cmds, verbMCPRemove, map[string]string{paramName: "docs"}); err == nil {
		t.Fatal("remove with a failing registry save must fail")
	}
	if got := docsEnv(t, store); got["TOKEN"] != knownMCPSecret {
		t.Fatalf("the vault lost the value of a server the registry still holds: %v", got)
	}
}

func TestMCPRemoveForgetsTheVaultEntries(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-mcp", paramMCPEnv: `{"TOKEN":"` + knownMCPSecret + `"}`}); err != nil {
		t.Fatal(err)
	}
	if _, err := runMCP(t, cmds, verbMCPRemove, map[string]string{paramName: "docs"}); err != nil {
		t.Fatal(err)
	}
	if len(store.SnapshotMCPServers()) != 0 {
		t.Fatal("remove must drop the server from the registry")
	}
	if _, err := mcpregistry.Resolve(context.Background(), mcp.Record{Name: "docs", EnvKeys: []string{"TOKEN"}}, mcpregistry.NewKeeper(vault.DefaultDir())); err == nil {
		t.Fatal("remove must leave no value of the server in the vault")
	}
}

func TestMCPRemoveErasesTheVaultEntriesOfAServerTheRegistryNoLongerHolds(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-mcp", paramMCPEnv: `{"TOKEN":"` + knownMCPSecret + `"}`}); err != nil {
		t.Fatal(err)
	}
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "notes", paramMCPCmd: "notes-mcp", paramMCPEnv: `{"KEY":"other-secret-406-value"}`}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RemoveMCPServer("docs"); err != nil {
		t.Fatal(err)
	}
	if _, err := runMCP(t, cmds, verbMCPRemove, map[string]string{paramName: "docs"}); err != nil {
		t.Fatalf("remove of a server the registry no longer holds, with its vault entry left: %v", err)
	}
	if _, err := mcpregistry.Resolve(context.Background(), mcp.Record{Name: "docs", EnvKeys: []string{"TOKEN"}}, mcpregistry.NewKeeper(vault.DefaultDir())); err == nil {
		t.Fatal("remove must erase the vault entry of the server the registry no longer holds")
	}
	if _, err := mcpregistry.Resolve(context.Background(), mcp.Record{Name: "notes", EnvKeys: []string{"KEY"}}, mcpregistry.NewKeeper(vault.DefaultDir())); err != nil {
		t.Fatalf("remove of docs must keep the vault entry of notes: %v", err)
	}
}

func TestMCPRemoveRetriedAfterTheVaultFailedErasesTheEntries(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-mcp", paramMCPEnv: `{"TOKEN":"` + knownMCPSecret + `"}`}); err != nil {
		t.Fatal(err)
	}
	vaultFile := filepath.Join(vault.DefaultDir(), "vault.json")
	intact, err := os.ReadFile(vaultFile)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(vaultFile, []byte("not a vault"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = runMCP(t, cmds, verbMCPRemove, map[string]string{paramName: "docs"})
	if err == nil || !strings.Contains(err.Error(), "mcp remove docs") {
		t.Fatalf("remove with the vault unreadable = %v, want a refusal that asks to run mcp remove docs again", err)
	}
	if len(store.SnapshotMCPServers()) != 0 {
		t.Fatal("the registry drops the server before the vault, so the failed remove leaves it out of the registry")
	}
	if err := os.WriteFile(vaultFile, intact, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runMCP(t, cmds, verbMCPRemove, map[string]string{paramName: "docs"}); err != nil {
		t.Fatalf("the retry of remove must succeed once it erases the entries: %v", err)
	}
	if _, err := mcpregistry.Resolve(context.Background(), mcp.Record{Name: "docs", EnvKeys: []string{"TOKEN"}}, mcpregistry.NewKeeper(vault.DefaultDir())); err == nil {
		t.Fatal("the retry must leave no vault entry of the server")
	}
}

func TestMCPRemoveOfAnUnknownServerIsRefusedWhenNeitherTheRegistryNorTheVaultHoldsIt(t *testing.T) {
	cmds, _ := mcpTestRegistry(t, fakeProbe("", false))
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "notes", paramMCPCmd: "notes-mcp", paramMCPEnv: `{"KEY":"other-secret-406-value"}`}); err != nil {
		t.Fatal(err)
	}
	_, err := runMCP(t, cmds, verbMCPRemove, map[string]string{paramName: "ghost"})
	if !errors.Is(err, mcp.ErrUnknownServer) {
		t.Fatalf("remove of a name the registry and the vault do not hold = %v, want an unknown server", err)
	}
}

func TestMCPDisableKeepsTheServerOutOfListedAsDisabled(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-mcp"}); err != nil {
		t.Fatal(err)
	}
	if _, err := runMCP(t, cmds, verbMCPDisable, map[string]string{paramName: "docs"}); err != nil {
		t.Fatal(err)
	}
	list, err := runMCP(t, cmds, verbMCPList, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(list, "disabled") {
		t.Fatalf("list = %q, want the server shown as disabled", list)
	}
	if got, _ := store.FindMCPServer("docs"); got.Status != mcp.StatusDisabled {
		t.Fatalf("status = %q, want disabled", got.Status)
	}
	if _, err := runMCP(t, cmds, verbMCPRestart, map[string]string{paramName: "docs"}); err == nil {
		t.Fatal("restart of a disabled server must be refused")
	}
	if _, err := runMCP(t, cmds, verbMCPEnable, map[string]string{paramName: "docs"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.FindMCPServer("docs"); got.Status != mcp.StatusPending {
		t.Fatalf("status after enable = %q, want pending", got.Status)
	}
}

func TestMCPEnableAndDisableRefuseUnknownNames(t *testing.T) {
	cmds, _ := mcpTestRegistry(t, fakeProbe("", false))
	for _, verb := range []string{verbMCPEnable, verbMCPDisable} {
		if _, err := runMCP(t, cmds, verb, map[string]string{paramName: "ghost"}); err == nil {
			t.Fatalf("%s of an unknown server must fail", verb)
		}
	}
}

func TestMCPListShowsTheTargetAndTheOrigin(t *testing.T) {
	cmds, _ := mcpTestRegistry(t, fakeProbe("", false))
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-mcp", paramMCPArgs: `["--read","--root","/srv"]`}); err != nil {
		t.Fatal(err)
	}
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "web", paramMCPURL: "https://mcp.example.test/sse"}); err != nil {
		t.Fatal(err)
	}
	list, err := runMCP(t, cmds, verbMCPList, nil)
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
	cmds, _ := mcpTestRegistry(t, fakeProbe("", false))
	file := filepath.Join(t.TempDir(), "banyan.json")
	if err := os.WriteFile(file, []byte(`{"mcpServers":{"docs":{"command":"docs-mcp"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runMCP(t, cmds, verbMCPImport, map[string]string{paramMCPFrom: file}); err != nil {
		t.Fatal(err)
	}
	list, err := runMCP(t, cmds, verbMCPList, nil)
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
	cmds, _ := mcpTestRegistry(t, fakeProbe("", false))
	_, err := runMCP(t, cmds, verbMCPImport, map[string]string{paramMCPFrom: "/dev/zero"})
	if err == nil || !strings.Contains(err.Error(), "/dev/zero") {
		t.Fatalf("import of /dev/zero = %v, want a refusal naming the file", err)
	}
}

func TestMCPImportRefusesAFileOverTheSizeLimit(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	file := filepath.Join(t.TempDir(), "big.json")
	if err := os.WriteFile(file, []byte(strings.Repeat(" ", mcpImportLimit+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := runMCP(t, cmds, verbMCPImport, map[string]string{paramMCPFrom: file})
	if err == nil || !strings.Contains(err.Error(), "1 MiB") {
		t.Fatalf("import of an oversized file = %v, want a refusal naming the limit", err)
	}
	if len(store.SnapshotMCPServers()) != 0 {
		t.Fatal("an oversized file must register nothing")
	}
}

func TestMCPImportAcceptsAFileAtTheSizeLimit(t *testing.T) {
	cmds, _ := mcpTestRegistry(t, fakeProbe("", false))
	body := `{"mcpServers":{"docs":{"command":"docs-mcp"}}}`
	padding := strings.Repeat(" ", mcpImportLimit-len(body))
	file := filepath.Join(t.TempDir(), "exact.json")
	if err := os.WriteFile(file, []byte(body+padding), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runMCP(t, cmds, verbMCPImport, map[string]string{paramMCPFrom: file}); err != nil {
		t.Fatalf("a file of exactly 1 MiB must be read: %v", err)
	}
}

func TestMCPImportRefusesInvalidNamesAndEnvKeys(t *testing.T) {
	cases := map[string]string{
		"invalid server name":   `{"mcpServers":{"my.server":{"command":"docs-mcp"}}}`,
		"equal sign in env key": `{"mcpServers":{"docs":{"command":"docs-mcp","env":{"A=B":"` + knownMCPSecret + `"}}}}`,
		"short env value":       `{"mcpServers":{"docs":{"command":"docs-mcp","env":{"TOKEN":"abc"}}}}`,
	}
	for label, body := range cases {
		t.Run(label, func(t *testing.T) {
			cmds, store := mcpTestRegistry(t, fakeProbe("", false))
			file := filepath.Join(t.TempDir(), "mcp.json")
			if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := runMCP(t, cmds, verbMCPImport, map[string]string{paramMCPFrom: file}); err == nil {
				t.Fatalf("import of %s must be refused", body)
			}
			if len(store.SnapshotMCPServers()) != 0 {
				t.Fatal("a refused import must register nothing")
			}
		})
	}
}

func TestMCPAddLocalizesAnEnvSyntaxErrorWithoutEchoingIt(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	_, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-mcp", paramMCPEnv: `{"TOKEN":"s3cr3tvalue"}Q`})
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
