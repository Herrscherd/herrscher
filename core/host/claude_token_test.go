package host

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

const claudeTokenSentinel = "herrscher-sentinel-claude-oauth-7c3d"

type tokenFixture struct {
	catalog  connectionCatalog
	store    *state.State
	tokens   claudeTokens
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
		tokens:   defaultClaudeTokens(),
		accounts: catalog.accounts,
	}
}

func tokenSecrets(input string) secretSource {
	return secretSource{in: strings.NewReader(input), prompt: io.Discard}
}

func addWithToken(t *testing.T, fx tokenFixture, ref, input string) (string, error) {
	t.Helper()
	args := map[string]string{connRefParam: ref, connTokenParam: "true"}
	return addConnectionWithToken(t.Context(), newHostMessages(), clitext.NewMessages(), i18n.English, fx.store, fx.catalog, tokenSecrets(input), fx.tokens, connectionInput(args))
}

func TestTokenIsStoredInTheVaultAndNoProfileFileIsWritten(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	got, found, err := fx.tokens.load(t.Context(), "claude:work")
	if err != nil || !found || got != claudeTokenSentinel {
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
		if strings.Contains(string(body), claudeTokenSentinel) {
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
	reply, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(reply, claudeTokenSentinel) {
		t.Fatalf("reply = %q, must not carry the token", reply)
	}
	for _, asJSON := range []bool{false, true} {
		text, listErr := listConnections(newHostMessages(), clitext.NewMessages(), i18n.English, fx.store, fx.catalog, asJSON)
		if listErr != nil {
			t.Fatal(listErr)
		}
		if !strings.Contains(text, "claude:work") || strings.Contains(text, claudeTokenSentinel) {
			t.Fatalf("list (json %v) = %q, want the row without the token", asJSON, text)
		}
	}
}

func TestSessionEnvCarriesTheStoredTokenAndNoProfile(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	req := BackendRequest{Connection: "claude:work", AccountRoot: fx.accounts}
	env, release, err := sessionEnv(t.Context(), newHostMessages(), req, contracts.VendorClaude, modelRoute{})
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	defer release()
	if env[claudeOAuthEnv] != claudeTokenSentinel {
		t.Fatalf("%s = %q, want the stored token in the session env", claudeOAuthEnv, env[claudeOAuthEnv])
	}
	for _, name := range []string{contracts.EnvAnthropicAPIKey, anthropicAuthEnv, contracts.EnvClaudeConfigDir} {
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
	root, _ := profileRoot(t, contracts.VendorClaude, "perso")
	req := BackendRequest{Connection: "claude:perso", AccountRoot: root, Account: "perso"}
	env, release, err := sessionEnv(t.Context(), newHostMessages(), req, contracts.VendorClaude, modelRoute{})
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	defer release()
	if _, ok := env[claudeOAuthEnv]; ok {
		t.Fatal("no token is stored: the session must not carry one")
	}
	if env[contracts.EnvClaudeConfigDir] == "" {
		t.Fatalf("env = %v, want the local profile when no token is stored", env)
	}
}

func TestTokenEnvCarriesOnlyTheOAuthToken(t *testing.T) {
	env := claudeTokenEnv(claudeTokenSentinel)
	if len(env) != 1 || env[claudeOAuthEnv] != claudeTokenSentinel {
		t.Fatalf("token env = %v, want only %s set to the stored token", env, claudeOAuthEnv)
	}
}

func TestRemoveForgetsTheTokenWithTheConnection(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	input := connectionInput(map[string]string{connRefParam: "claude:work"})
	if err := removeConnectionWithToken(t.Context(), newHostMessages(), fx.store, fx.catalog, fx.tokens, input); err != nil {
		t.Fatal(err)
	}
	if _, found, err := fx.tokens.load(t.Context(), "claude:work"); err != nil || found {
		t.Fatalf("after remove: found %v, err %v; want the token forgotten", found, err)
	}
	if rows := connectionRowsOf(t, fx.catalog, fx.store); len(rows) != 0 {
		t.Fatalf("rows = %+v, want none after the remove", rows)
	}
}

func TestRemoveRefusedForABoundConnectionKeepsItsToken(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	if err := fx.store.AddSession(state.Session{Name: "s1", ChannelID: "c1", Connection: "claude:work"}); err != nil {
		t.Fatal(err)
	}
	input := connectionInput(map[string]string{connRefParam: "claude:work"})
	var inUse *state.ConnectionInUseError
	if err := removeConnectionWithToken(t.Context(), newHostMessages(), fx.store, fx.catalog, fx.tokens, input); !errors.As(err, &inUse) {
		t.Fatalf("err = %v, want the removal refused because a live session uses the connection", err)
	}
	if _, found, err := fx.tokens.load(t.Context(), "claude:work"); err != nil || !found {
		t.Fatalf("found %v, err %v; want the token kept when the removal is refused", found, err)
	}
	if rows := connectionRowsOf(t, fx.catalog, fx.store); len(rows) != 1 {
		t.Fatalf("rows = %+v, want the connection still declared", rows)
	}
}

func TestOrphanTokenWarnsTheOperatorWithTheRemovalCommand(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	fx.tokens = claudeTokens{dir: blocker}
	input := connectionInput(map[string]string{connRefParam: "claude:work"})
	err := removeConnectionWithToken(t.Context(), newHostMessages(), fx.store, fx.catalog, fx.tokens, input)
	var warning *hostWrapError
	if !errors.As(err, &warning) {
		t.Fatalf("err = %v, want the orphan token warning", err)
	}
	const command = "herrscher vault rm claude-oauth.work"
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		if text := warning.render(warning.messages, lang); !strings.Contains(text, command) {
			t.Fatalf("%v warning = %q, want the exact removal command %q", lang, text, command)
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
	fx.tokens = claudeTokens{dir: blocker}
	_, err := addWithToken(t, fx, "claude:work", claudeTokenSentinel+"\n")
	if err == nil {
		t.Fatal("add with an unwritable vault must fail")
	}
	if strings.Contains(err.Error(), claudeTokenSentinel) {
		t.Fatalf("err = %q, must not carry the token", err)
	}
	if rows := connectionRowsOf(t, fx.catalog, fx.store); len(rows) != 0 {
		t.Fatalf("rows = %+v, want the declared connection rolled back", rows)
	}
}

func TestTokenIsRefusedForANonClaudeConnection(t *testing.T) {
	fx := isolateTokenTest(t)
	_, err := addWithToken(t, fx, "codex:work", claudeTokenSentinel+"\n")
	if !errors.Is(err, errConnectionTokenVendor) {
		t.Fatalf("err = %v, want the token refusal for a non-claude connection", err)
	}
	if rows := connectionRowsOf(t, fx.catalog, fx.store); len(rows) != 0 {
		t.Fatalf("rows = %+v, want nothing declared", rows)
	}
}

func TestEmptyTokenIsRefusedAndNothingIsDeclared(t *testing.T) {
	fx := isolateTokenTest(t)
	_, err := addWithToken(t, fx, "claude:work", "   \n")
	if !errors.Is(err, errConnectionTokenEmpty) {
		t.Fatalf("err = %v, want the empty token refusal", err)
	}
	if rows := connectionRowsOf(t, fx.catalog, fx.store); len(rows) != 0 {
		t.Fatalf("rows = %+v, want nothing declared", rows)
	}
}

func TestTokenOptionOffKeepsTheTokenFreeAddition(t *testing.T) {
	fx := isolateTokenTest(t)
	input := connectionInput(map[string]string{connRefParam: "claude:work"})
	if _, err := addConnectionWithToken(t.Context(), newHostMessages(), clitext.NewMessages(), i18n.English, fx.store, fx.catalog, tokenSecrets(""), fx.tokens, input); err != nil {
		t.Fatal(err)
	}
	if _, found, err := fx.tokens.load(t.Context(), "claude:work"); err != nil || found {
		t.Fatalf("found %v, err %v: no token must be stored without --token", found, err)
	}
	if rows := connectionRowsOf(t, fx.catalog, fx.store); len(rows) != 1 {
		t.Fatalf("rows = %+v, want the connection declared", rows)
	}
}

func TestVaultNameOfAClaudeConnectionIsItsProfileName(t *testing.T) {
	if got := claudeTokenVaultName("claude:work"); got != "claude-oauth.work" {
		t.Fatalf("vault name = %q, want claude-oauth.work", got)
	}
}

func TestTokenVaultRoundTripsThroughTheVaultPackage(t *testing.T) {
	isolateTokenTest(t)
	dir := t.TempDir()
	tokens := claudeTokens{dir: dir}
	if err := tokens.store(t.Context(), "claude:perso", claudeTokenSentinel); err != nil {
		t.Fatal(err)
	}
	opened, err := vault.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	value, err := opened.Value("claude-oauth.perso")
	if err != nil || value != claudeTokenSentinel {
		t.Fatalf("vault value = %q, %v; want the token under claude-oauth.perso", value, err)
	}
}
