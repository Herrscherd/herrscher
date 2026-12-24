package host

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/localized"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

const tokenSentinel = "herrscher-sentinel-testbackend-oauth-7c3d"

type tokenFixture struct {
	catalog  connectionCatalog
	store    *state.State
	tokens   connectionTokens
	accounts string
}

func isolateTokenTest(t *testing.T) tokenFixture {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	keyring.MockInit()
	catalog := connectionTestCatalog(t, "")
	return tokenFixture{
		catalog:  catalog,
		store:    connectionTestState(t),
		tokens:   defaultConnectionTokens(),
		accounts: catalog.accounts,
	}
}

func tokenSecrets(input string) secretSource {
	return secretSource{in: strings.NewReader(input), prompt: io.Discard}
}

func addWithToken(t *testing.T, fx tokenFixture, ref, input string) (string, error) {
	t.Helper()
	args := map[string]string{connRefParam: ref, connTokenParam: "true"}
	return addConnectionWithToken(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, fx.store, fx.catalog, tokenSecrets(input), fx.tokens, connectionInput(args))
}

func TestTokenIsStoredInTheVaultAndNoProfileFileIsWritten(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "testbackend:work", tokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	got, found, err := fx.tokens.load(t.Context(), "testbackend:work")
	if err != nil || !found || got != tokenSentinel {
		t.Fatalf("load = %q, %v, %v; want the stored token", got, found, err)
	}
	if _, statErr := os.Stat(fx.accounts); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("accounts dir stat = %v, want no profile written", statErr)
	}
	assertNoPlaintextUnder(t, fx.tokens.dir)
}

func assertNoPlaintextUnder(t *testing.T, dir string) {
	t.Helper()
	walkErr := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		body, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if strings.Contains(string(body), tokenSentinel) {
			t.Fatalf("%s holds the token in clear", path)
		}
		return nil
	})
	if walkErr != nil {
		t.Fatal(walkErr)
	}
}

func TestTokenIsAbsentFromTheReplyAndTheList(t *testing.T) {
	fx := isolateTokenTest(t)
	reply, err := addWithToken(t, fx, "testbackend:work", tokenSentinel+"\n")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(reply, tokenSentinel) {
		t.Fatalf("reply = %q, must not carry the token", reply)
	}
	for _, asJSON := range []bool{false, true} {
		text, listErr := listConnectionsRendered(t.Context(), clitext.NewMessages(), clitext.NewMessages(), fx.store, fx.catalog, asJSON)
		if listErr != nil {
			t.Fatal(listErr)
		}
		if !strings.Contains(text, "testbackend:work") || strings.Contains(text, tokenSentinel) {
			t.Fatalf("list (json %v) = %q, want the row without the token", asJSON, text)
		}
	}
}

func TestSessionEnvCarriesTheStoredTokenAndNoProfile(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "testbackend:work", tokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	req := BackendRequest{Connection: "testbackend:work", AccountRoot: fx.accounts, Person: state.LocalPersonID}
	env, release, err := sessionEnv(WithLocalOperator(t.Context()), clitext.NewMessages(), req, backendfixture.Kind, modelRoute{})
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	defer release()
	if env[backendfixture.TokenEnv] != tokenSentinel {
		t.Fatalf("%s = %q, want the stored token in the session env", backendfixture.TokenEnv, env[backendfixture.TokenEnv])
	}
	for _, name := range []string{backendfixture.GatewayKeyEnv, backendfixture.HomeEnv} {
		if _, present := env[name]; present {
			t.Fatalf("%s is in a token session env, want it absent: an empty value is still a value for the CLI", name)
		}
	}
	if _, statErr := os.Stat(fx.accounts); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("accounts dir stat = %v, want no profile written for a token session", statErr)
	}
}

func TestWithoutAStoredTokenTheProfileOptionStillApplies(t *testing.T) {
	isolateTokenTest(t)
	root, _ := profileRoot(t, backendfixture.Kind, "perso")
	req := BackendRequest{Connection: "testbackend:perso", AccountRoot: root, Account: "perso", Person: state.LocalPersonID}
	env, release, err := sessionEnv(t.Context(), clitext.NewMessages(), req, backendfixture.Kind, modelRoute{})
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	defer release()
	if _, ok := env[backendfixture.TokenEnv]; ok {
		t.Fatal("no token is stored: the session must not carry one")
	}
	if env[backendfixture.HomeEnv] == "" {
		t.Fatalf("env = %v, want the local profile when no token is stored", env)
	}
}

func TestTokenEnvCarriesOnlyTheOAuthToken(t *testing.T) {
	env := tokenEnv(contracts.TokenDeclaration{Env: backendfixture.TokenEnv}, tokenSentinel)
	if len(env) != 1 || env[backendfixture.TokenEnv] != tokenSentinel {
		t.Fatalf("token env = %v, want only %s set to the stored token", env, backendfixture.TokenEnv)
	}
}

func TestRemoveForgetsTheTokenWithTheConnection(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "testbackend:work", tokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	input := connectionInput(map[string]string{connRefParam: "testbackend:work"})
	if err := removeConnectionWithToken(WithLocalOperator(t.Context()), clitext.NewMessages(), fx.store, fx.catalog, fx.tokens, input); err != nil {
		t.Fatal(err)
	}
	if _, found, err := fx.tokens.load(WithLocalOperator(t.Context()), "testbackend:work"); err != nil || found {
		t.Fatalf("after remove: found %v, err %v; want the token forgotten", found, err)
	}
	if rows := connectionRowsOf(t, fx.catalog, fx.store); len(rows) != 0 {
		t.Fatalf("rows = %+v, want none after the remove", rows)
	}
}

func TestRemoveRefusedForABoundConnectionKeepsItsToken(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "testbackend:work", tokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	if err := fx.store.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "s1", ChannelID: "c1", Connection: "testbackend:work"}, nil); err != nil {
		t.Fatal(err)
	}
	input := connectionInput(map[string]string{connRefParam: "testbackend:work"})
	var inUse *state.ConnectionInUseError
	if err := removeConnectionWithToken(WithLocalOperator(t.Context()), clitext.NewMessages(), fx.store, fx.catalog, fx.tokens, input); !errors.As(err, &inUse) {
		t.Fatalf("err = %v, want the removal refused because a live session uses the connection", err)
	}
	if _, found, err := fx.tokens.load(t.Context(), "testbackend:work"); err != nil || !found {
		t.Fatalf("found %v, err %v; want the token kept when the removal is refused", found, err)
	}
	if rows := connectionRowsOf(t, fx.catalog, fx.store); len(rows) != 1 {
		t.Fatalf("rows = %+v, want the connection still declared", rows)
	}
}

func TestOrphanTokenWarnsTheOperatorWithTheRemovalCommand(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "testbackend:work", tokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	fx.tokens = connectionTokens{dir: blocker}
	input := connectionInput(map[string]string{connRefParam: "testbackend:work"})
	err := removeConnectionWithToken(WithLocalOperator(t.Context()), clitext.NewMessages(), fx.store, fx.catalog, fx.tokens, input)
	var warning *localized.Error
	if !errors.As(err, &warning) {
		t.Fatalf("err = %v, want the orphan token warning", err)
	}
	const command = "herrscher vault rm " + backendfixture.TokenVaultPrefix + "work"
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		if text, renderErr := warning.Render(lang); renderErr != nil || !strings.Contains(text, command) {
			t.Fatalf("%v warning = %q, %v, want the exact removal command %q", lang, text, renderErr, command)
		}
	}
	if rows := connectionRowsOf(t, fx.catalog, fx.store); len(rows) != 0 {
		t.Fatalf("rows = %+v, want the connection removed even though its token stays", rows)
	}
}

func TestStoreFailureRollsTheDeclaredConnectionBack(t *testing.T) {
	fx := isolateTokenTest(t)
	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	fx.tokens = connectionTokens{dir: blocker}
	_, err := addWithToken(t, fx, "testbackend:work", tokenSentinel+"\n")
	if err == nil {
		t.Fatal("add with an unwritable vault must fail")
	}
	if strings.Contains(err.Error(), tokenSentinel) {
		t.Fatalf("err = %q, must not carry the token", err)
	}
	if rows := connectionRowsOf(t, fx.catalog, fx.store); len(rows) != 0 {
		t.Fatalf("rows = %+v, want the declared connection rolled back", rows)
	}
}

func TestTokenIsRefusedForAConnectionOfAKindWithoutOne(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	plain := testBackendPlugin("plainkind")
	plain.Declaration.Gateway = contracts.GatewayEnv{BaseURLEnv: "PLAINKIND_BASE_URL"}
	contracts.Default.Register(plain)
	fx := isolateTokenTest(t)
	_, err := addWithToken(t, fx, "plainkind:work", tokenSentinel+"\n")
	if !errors.Is(err, errConnectionTokenVendor) {
		t.Fatalf("err = %v, want the token refusal for a connection of a kind without a token", err)
	}
	if rows := connectionRowsOf(t, fx.catalog, fx.store); len(rows) != 0 {
		t.Fatalf("rows = %+v, want nothing declared", rows)
	}
}

func TestEmptyTokenIsRefusedAndNothingIsDeclared(t *testing.T) {
	fx := isolateTokenTest(t)
	_, err := addWithToken(t, fx, "testbackend:work", "   \n")
	if !errors.Is(err, errConnectionTokenEmpty) {
		t.Fatalf("err = %v, want the empty token refusal", err)
	}
	if rows := connectionRowsOf(t, fx.catalog, fx.store); len(rows) != 0 {
		t.Fatalf("rows = %+v, want nothing declared", rows)
	}
}

func TestTokenOptionOffKeepsTheTokenFreeAddition(t *testing.T) {
	fx := isolateTokenTest(t)
	input := connectionInput(map[string]string{connRefParam: "testbackend:work"})
	if _, err := addConnectionWithToken(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, fx.store, fx.catalog, tokenSecrets(""), fx.tokens, input); err != nil {
		t.Fatal(err)
	}
	if _, found, err := fx.tokens.load(WithLocalOperator(t.Context()), "testbackend:work"); err != nil || found {
		t.Fatalf("found %v, err %v: no token must be stored without --token", found, err)
	}
	if rows := connectionRowsOf(t, fx.catalog, fx.store); len(rows) != 1 {
		t.Fatalf("rows = %+v, want the connection declared", rows)
	}
}

func TestVaultNameOfATokenConnectionIsItsProfileName(t *testing.T) {
	if got := tokenVaultName(backendfixture.TokenVaultPrefix, "testbackend:work"); got != backendfixture.TokenVaultPrefix+"work" {
		t.Fatalf("vault name = %q, want %swork", got, backendfixture.TokenVaultPrefix)
	}
}

func TestTokenVaultRoundTripsThroughTheVaultPackage(t *testing.T) {
	isolateTokenTest(t)
	dir := t.TempDir()
	tokens := connectionTokens{dir: dir}
	if err := tokens.store(t.Context(), "testbackend:perso", tokenSentinel); err != nil {
		t.Fatal(err)
	}
	opened, err := vault.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	value, err := opened.Value(backendfixture.TokenVaultPrefix + "perso")
	if err != nil || value != tokenSentinel {
		t.Fatalf("vault value = %q, %v; want the token under the perso profile", value, err)
	}
}
