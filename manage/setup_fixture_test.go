package manage

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	kindConsole = "console"
	kindHarbor  = "harbor"
	kindLagoon  = "lagoon"
	kindBanyan  = "banyan"
	kindCedar   = "cedar"
	kindCypress = "cypress"
	kindPine    = "pine"
	kindAcacia  = "acacia"
	kindLedger  = "ledger"

	modConsole = hostModule + "/plugins/" + kindConsole
	modHarbor  = "example.com/" + kindHarbor
	modLagoon  = "example.com/" + kindLagoon
	modBanyan  = "example.com/" + kindBanyan
	modCedar   = "example.com/" + kindCedar
	modCypress = "example.com/" + kindCypress
	modPine    = "example.com/" + kindPine
	modAcacia  = "example.com/" + kindAcacia
	modLedger  = "example.com/" + kindLedger

	screenHarbor = moduleScreenPrefix + modHarbor
	screenLagoon = moduleScreenPrefix + modLagoon
	screenBanyan = moduleScreenPrefix + modBanyan
	screenCedar  = moduleScreenPrefix + modCedar
	screenPine   = moduleScreenPrefix + modPine
	screenAcacia = moduleScreenPrefix + modAcacia
	screenLedger = moduleScreenPrefix + modLedger

	envHarborToken = "HARBOR_TOKEN"
	envHarborUser  = "HARBOR_USER"
	envLagoonToken = "LAGOON_TOKEN"
	envLagoonUser  = "LAGOON_USER"
	envBanyanKey   = "BANYAN_KEY"
	envPineKey     = "PINE_KEY"
	envCypressKey  = "CYPRESS_KEY"
	envLedgerDir   = "LEDGER_DIR"
	fieldCedarKey  = modCedar + " key"

	textHarborProbe   = "fixture.harbor.probe"
	textHarborOK      = "fixture.harbor.ok"
	textHarborRefused = "fixture.harbor.refused"
	textLagoonBad     = "fixture.lagoon.bad"
	textBanyanAccount = "fixture.banyan.account"
	textPineAccount   = "fixture.pine.account"
	textAcaciaLogin   = "fixture.acacia.login"
	textAcaciaOK      = "fixture.acacia.ok"
	textLedgerProbe   = "fixture.ledger.probe"
	textLedgerOK      = "fixture.ledger.ok"

	ledgerPlaceholder = "~/.ledger"
	unreachableToken  = "token-of-no-answer"
)

var errFixture = errors.New("exit status 1")

func fixtureCatalog() fstest.MapFS {
	type entry struct {
		ID    string `json:"id"`
		Other string `json:"other"`
	}
	keys := []string{
		"fixture.about", "fixture.token", "fixture.user", "fixture.hint", textHarborProbe, textHarborRefused,
		textLagoonBad, textBanyanAccount, textPineAccount, textAcaciaLogin, textLedgerProbe, textLedgerOK,
	}
	entries := []entry{{textHarborOK, "harbor bot {{.Name}}"}, {textAcaciaOK, "{{.Count}} models"}}
	for _, key := range keys {
		entries = append(entries, entry{key, "text of " + key})
	}
	data, err := json.Marshal(entries)
	if err != nil {
		panic(err)
	}
	return fstest.MapFS{"en.json": {Data: data}, "fr.json": {Data: data}}
}

func emptyCatalog() fstest.MapFS {
	return fstest.MapFS{"en.json": {Data: []byte("[]")}, "fr.json": {Data: []byte("[]")}}
}

func fixturePlugins() []contracts.Plugin {
	ask := func(name string) func(string) []string {
		return func(prompt string) []string { return []string{name, "-p", prompt} }
	}
	plugins := []contracts.Plugin{
		fixturePlugin(catBackend, kindBanyan, 0, true, ask(kindBanyan), &contracts.SetupScreen{Title: "fixture.hint", Modes: []contracts.SetupMode{
			{Form: contracts.LoginBrowser, Label: textBanyanAccount, Check: contracts.SetupCheck{Background: true, Run: checkAccount(kindBanyan)}},
			{Form: contracts.LoginKey, Fields: []contracts.SetupField{{Key: "key", Env: envBanyanKey, Hint: "fixture.hint", Secret: true, Required: true}}, Check: contracts.SetupCheck{Reads: []string{"key"}, Background: true, Run: checkKey}},
		}}),
		fixturePlugin(catBackend, kindCedar, 1, false, func(prompt string) []string { return []string{kindCedar, "exec", prompt} }, &contracts.SetupScreen{Modes: []contracts.SetupMode{
			{Form: contracts.LoginDevice, Label: textBanyanAccount, Check: contracts.SetupCheck{Run: checkAccount(kindCedar)}},
			{Form: contracts.LoginKey, Fields: []contracts.SetupField{{Key: "key", Secret: true}}, Check: contracts.SetupCheck{Reads: []string{"key"}, Run: pipeKey}},
		}}),
		fixturePlugin(catBackend, kindCypress, 2, false, ask(kindCypress), &contracts.SetupScreen{Modes: []contracts.SetupMode{{
			Fields: []contracts.SetupField{{Key: "key", Env: envCypressKey, Label: "fixture.token", Secret: true, Required: true}},
		}}}),
		fixturePlugin(catBackend, kindPine, 3, false, ask(kindPine), &contracts.SetupScreen{Modes: []contracts.SetupMode{
			{Form: contracts.LoginBrowser, Label: textPineAccount, Check: contracts.SetupCheck{Run: checkAccount(kindPine)}},
			{Form: contracts.LoginKey, Fields: []contracts.SetupField{{Key: "key", Env: envPineKey, Secret: true, Required: true}}, Check: contracts.SetupCheck{Reads: []string{"key"}, Run: checkKey}},
		}}),
		fixturePlugin(catBackend, kindAcacia, 4, false, nil, &contracts.SetupScreen{Modes: []contracts.SetupMode{
			{Form: contracts.LoginBrowser, Action: textAcaciaLogin, Check: contracts.SetupCheck{Run: countModels}},
		}}),
		fixturePlugin(catGateway, kindLagoon, 2, false, nil, &contracts.SetupScreen{Validate: validateLagoon, Modes: []contracts.SetupMode{{
			Fields: []contracts.SetupField{{Key: "token", Env: envLagoonToken, Label: "fixture.token", Secret: true, Required: true}, {Key: "user", Env: envLagoonUser, Label: "fixture.user"}},
			Action: textHarborProbe,
			Check:  contracts.SetupCheck{Reads: []string{"token"}, Background: true, Run: checkBot},
		}}}),
		fixturePlugin(catGateway, kindHarbor, 1, true, nil, &contracts.SetupScreen{Intro: "fixture.hint", Modes: []contracts.SetupMode{{
			Fields: []contracts.SetupField{{Key: "token", Env: envHarborToken, Label: "fixture.token", Secret: true, Required: true}, {Key: "user", Env: envHarborUser, Label: "fixture.user"}},
			Action: textHarborProbe,
			Check:  contracts.SetupCheck{Reads: []string{"token"}, Background: true, Run: checkBot},
		}}}),
		fixturePlugin(catMemory, kindLedger, 0, true, nil, &contracts.SetupScreen{Modes: []contracts.SetupMode{{
			Fields: []contracts.SetupField{{Key: "dir", Env: envLedgerDir, Label: "fixture.user", Placeholder: ledgerPlaceholder, Path: true, Summary: true}},
			Action: textLedgerProbe,
			Check:  contracts.SetupCheck{Reads: []string{"dir"}, Run: checkLedger},
		}}}),
		fixturePlugin(catGateway, kindConsole, 0, true, nil, nil),
	}
	plugins[0].Catalog = fixtureCatalog()
	plugins[3].Declaration.StatusEnvDrop = []string{"PINE_KEY", "PINE_OTHER_KEY"}
	plugins[5].Manifest.Config = []contracts.Setting{{Key: "owner", Env: envLagoonUser}, {Key: "users", Env: "LAGOON_USERS"}}
	plugins[8].Setup.Module = modConsole
	return plugins
}

func fixturePlugin(category, kind string, order int, recommended bool, trial func(string) []string, screen *contracts.SetupScreen) contracts.Plugin {
	return contracts.Plugin{
		Manifest:    contracts.Manifest{Kind: kind, Category: contracts.Category(category)},
		Catalog:     emptyCatalog(),
		Declaration: &contracts.BackendDeclaration{Login: contracts.LoginDeclaration{Command: []string{kind, "login"}, Form: contracts.LoginBrowser}},
		Setup:       &contracts.SetupDeclaration{Module: "example.com/" + kind, About: "fixture.about", Order: order, Recommended: recommended, Trial: trial, Screen: screen},
	}
}

func fixtureModules() setupModules {
	modules, err := joinModules(fixturePlugins(), []byte("[]"))
	if err != nil {
		panic(err)
	}
	return modules
}

func checkBot(ctx context.Context, probe contracts.SetupProbe) contracts.SetupResult {
	var bot struct {
		Username string `json:"username"`
	}
	token := probe.Values["token"]
	status, err := probe.GetJSON(ctx, "https://fixture.example/bot/"+token, http.Header{"Authorization": {token}}, &bot)
	switch {
	case err != nil:
		return contracts.SetupResult{Err: err}
	case status != http.StatusOK:
		return contracts.SetupResult{Message: contracts.SetupMessage{Key: textHarborRefused}}
	}
	return contracts.SetupResult{State: contracts.SetupPassed, Message: contracts.SetupMessage{Key: textHarborOK, Params: map[string]any{"Name": bot.Username}}}
}

func checkKey(ctx context.Context, probe contracts.SetupProbe) contracts.SetupResult {
	key := probe.Values["key"]
	if key == "" {
		return contracts.SetupResult{State: contracts.SetupKeyEmpty}
	}
	status, err := probe.GetJSON(ctx, "https://fixture.example/key", http.Header{"Authorization": {key}}, nil)
	switch {
	case err != nil:
		return contracts.SetupResult{Err: err}
	case status != http.StatusOK:
		return contracts.SetupResult{State: contracts.SetupKeyRefused}
	}
	return contracts.SetupResult{State: contracts.SetupKeyAccepted}
}

func checkAccount(kind string) func(context.Context, contracts.SetupProbe) contracts.SetupResult {
	return func(ctx context.Context, probe contracts.SetupProbe) contracts.SetupResult {
		out, err := probe.Command(ctx, "", kind, "status")
		account, signedIn := strings.CutPrefix(strings.TrimSpace(string(out)), "in as ")
		switch {
		case errors.Is(err, exec.ErrNotFound):
			return contracts.SetupResult{State: contracts.SetupCommandMissing, Name: kind}
		case err != nil:
			return contracts.SetupResult{Err: err}
		case !signedIn:
			return contracts.SetupResult{State: contracts.SetupSignedOut}
		}
		return contracts.SetupResult{State: contracts.SetupSignedIn, Name: account}
	}
}

func pipeKey(ctx context.Context, probe contracts.SetupProbe) contracts.SetupResult {
	if _, err := probe.Command(ctx, probe.Values["key"], kindCedar, "login", "--with-key"); err != nil {
		return contracts.SetupResult{Err: err}
	}
	return checkAccount(kindCedar)(ctx, probe)
}

func countModels(ctx context.Context, probe contracts.SetupProbe) contracts.SetupResult {
	out, err := probe.Command(ctx, "", kindAcacia, "models")
	if err != nil {
		return contracts.SetupResult{State: contracts.SetupSignedOut}
	}
	return contracts.SetupResult{State: contracts.SetupPassed, Message: contracts.SetupMessage{Key: textAcaciaOK, Params: map[string]any{"Count": len(strings.Fields(string(out)))}}}
}

func checkLedger(_ context.Context, probe contracts.SetupProbe) contracts.SetupResult {
	if strings.HasPrefix(probe.Values["dir"], "/") {
		return contracts.SetupResult{State: contracts.SetupPassed, Message: contracts.SetupMessage{Key: textLedgerOK}}
	}
	return contracts.SetupResult{Err: errFixture}
}

func validateLagoon(config contracts.PluginConfig) *contracts.SetupMessage {
	if _, err := strconv.Atoi(config.Get("owner") + config.Get("users")); err != nil {
		return &contracts.SetupMessage{Key: textLagoonBad}
	}
	return nil
}

type roundTrip func(*http.Request) (*http.Response, error)

func (answer roundTrip) RoundTrip(request *http.Request) (*http.Response, error) {
	return answer(request)
}

func fixtureSite(request *http.Request) (*http.Response, error) {
	if request.Header.Get("Authorization") == unreachableToken {
		return nil, errFixture
	}
	recorder := httptest.NewRecorder()
	if !slices.Contains([]string{"good-token", "good-key"}, request.Header.Get("Authorization")) {
		recorder.WriteHeader(http.StatusUnauthorized)
	}
	if _, err := recorder.WriteString(`{"username":"herrscher-bot"}`); err != nil {
		return nil, err
	}
	return recorder.Result(), nil
}
