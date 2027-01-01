package modelcmd

import (
	"encoding/json"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

func TestModelsListJSONShape(t *testing.T) {
	entries := []modelcatalog.Entry{{
		Vendor: "banyan",
		ModelSpec: contracts.ModelSpec{
			ID: "banyan-opal-5", Label: "Opal 5", Arg: "banyan-opal-5",
			Efforts: []string{"low", "high"}, Route: contracts.RouteNative,
		},
		Rates: modelcatalog.Rates{Input: 5},
	}}
	out, err := modelsListJSON(entries, nil)
	if err != nil {
		t.Fatalf("modelsListJSON: %v", err)
	}
	var got struct {
		Models []struct {
			ID         string   `json:"id"`
			Label      string   `json:"label"`
			Efforts    []string `json:"efforts"`
			Route      string   `json:"route"`
			InputPrice float64  `json:"inputPrice"`
			Vendor     string   `json:"vendor"`
		} `json:"models"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, out)
	}
	if len(got.Models) != 1 {
		t.Fatalf("got %d models, want 1", len(got.Models))
	}
	m := got.Models[0]
	if m.ID != "banyan-opal-5" || m.Label != "Opal 5" || m.Route != "native" || m.Vendor != "banyan" || m.InputPrice != 5 {
		t.Fatalf("unexpected payload: %+v", m)
	}
	if len(m.Efforts) != 2 {
		t.Fatalf("efforts = %v", m.Efforts)
	}
}

func TestModelsListJSONNeverLeaksArg(t *testing.T) {
	entries := []modelcatalog.Entry{{Vendor: "banyan", ModelSpec: contracts.ModelSpec{
		ID: "x", Label: "X", Arg: "SECRET-ARG-VALUE", Route: contracts.RouteNative,
	}}}
	out, listErr := modelsListJSON(entries, nil)
	obs.LogCleanup(listErr)
	if strings.Contains(out, "SECRET-ARG-VALUE") {
		t.Fatalf("Arg leaked into the JSON payload: %s", out)
	}
}

func TestModelsListJSONEmptyIsAnArrayNotNull(t *testing.T) {
	out, err := modelsListJSON(nil, nil)
	if err != nil {
		t.Fatalf("modelsListJSON(nil, nil): %v", err)
	}
	if !strings.Contains(out, `"models":[]`) {
		t.Fatalf("empty catalog rendered as %s, want an empty array", out)
	}
}

func TestModelsListJSONCarriesPricesWindowAndHidden(t *testing.T) {
	out, err := modelsListJSON([]modelcatalog.Entry{{Vendor: "banyan", ModelSpec: contracts.ModelSpec{
		ID: "banyan-long", Label: "Long", Arg: "banyan-long", Route: contracts.RouteNative,
		ContextWindow: 1_000_000, Hidden: true,
	}, Rates: modelcatalog.Rates{Input: 5, Output: 25, CacheRead: 0.5, CacheWrite: 6.25}}}, nil)
	if err != nil {
		t.Fatalf("modelsListJSON: %v", err)
	}
	var got struct {
		Models []map[string]any `json:"models"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, out)
	}
	if len(got.Models) != 1 {
		t.Fatalf("got %d models, want 1", len(got.Models))
	}
	m := got.Models[0]
	if m["outputPrice"] != 25.0 || m["cacheReadPrice"] != 0.5 || m["cacheWritePrice"] != 6.25 || m["contextWindow"] != 1_000_000.0 || m["hidden"] != true {
		t.Fatalf("payload lacks prices, window or hidden flag: %v", m)
	}
}

func modelsListJSON(entries []modelcatalog.Entry, logins []modelcatalog.PendingLogin) (string, error) {
	out, err := json.Marshal(modelsListing{entries: entries, logins: logins})
	return string(out), err
}

func modelsListText(t *testing.T, messages *clitext.Messages, lang i18n.Language, entries []modelcatalog.Entry, logins []modelcatalog.PendingLogin) string {
	t.Helper()
	text, err := modelsListing{entries: entries, logins: logins}.RenderText(messages, lang)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestModelsListTextFollowsTheLanguage(t *testing.T) {
	if got := modelsListText(t, clitext.NewMessages(), i18n.French, nil, nil); got != "aucun modèle proposé avec la politique de routage actuelle" {
		t.Fatalf("modelsListText(clitext.NewMessages(), fr, none) = %q", got)
	}
	if got := modelsListText(t, clitext.NewMessages(), i18n.English, nil, nil); got != "no models offered under the current route policy" {
		t.Fatalf("modelsListText(clitext.NewMessages(), en, none) = %q", got)
	}
}

func TestModelsListJSONNamesTheSignedOutVendors(t *testing.T) {
	cases := map[string]struct {
		logins []modelcatalog.PendingLogin
		want   string
	}{
		"none": {modelcatalog.Sources{}.PendingLogins(nil, contracts.PolicyAll), `[]`},
		"one":  {[]modelcatalog.PendingLogin{{Vendor: "alpha", Command: "alpha login"}}, `[{"vendor":"alpha","command":"alpha login"}]`},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			out, err := modelsListJSON(nil, test.logins)
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]json.RawMessage
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatal(err)
			}
			if string(got["signedOut"]) != test.want {
				t.Fatalf("signedOut = %s, want %s", got["signedOut"], test.want)
			}
		})
	}
}

func TestASignedOutVendorIsToldHowToSignIn(t *testing.T) {
	alone := modelcatalog.Outcome{Vendor: "alpha", SignedOut: true, Err: plugin.ErrSignedOut}
	guided := alone
	guided.Login = "alpha login"
	cases := map[string]struct {
		outcome modelcatalog.Outcome
		want    string
	}{
		"with a login command":    {guided, "alpha        non connecté : lancez `alpha login`, puis `herrscher models refresh`"},
		"without a login command": {alone, "alpha        non connecté : connectez-vous chez ce fournisseur, puis `herrscher models refresh`"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			if got := RefreshText(clitext.NewMessages(), i18n.French, []modelcatalog.Outcome{test.outcome}); got != test.want {
				t.Fatalf("RefreshText = %q, want %q", got, test.want)
			}
		})
	}
	listed := modelsListText(t, clitext.NewMessages(), i18n.French, nil, []modelcatalog.PendingLogin{{Vendor: "alpha", Command: "alpha login"}})
	if want := cases["with a login command"].want; listed != want {
		t.Fatalf("models list = %q, want the same advice %q", listed, want)
	}
}

func TestARefreshedVendorTakesOneLine(t *testing.T) {
	text := RefreshText(clitext.NewMessages(), i18n.French, []modelcatalog.Outcome{{Vendor: "alpha", Refreshed: true, Count: 2}})
	if !strings.HasPrefix(text, "alpha ") || strings.Contains(text, "\n") {
		t.Fatalf("RefreshText = %q, want one line for alpha", text)
	}
}
