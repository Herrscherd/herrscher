package host

import (
	"encoding/json"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func TestModelsListJSONShape(t *testing.T) {
	entries := []CatalogEntry{{
		Vendor: "banyan",
		ModelSpec: contracts.ModelSpec{
			ID: "banyan-opal-5", Label: "Opal 5", Arg: "banyan-opal-5",
			Efforts: []string{"low", "high"}, Route: contracts.RouteNative,
		},
		rates: modelRates{input: 5},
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
	entries := []CatalogEntry{{Vendor: "banyan", ModelSpec: contracts.ModelSpec{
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
	out, err := modelsListJSON([]CatalogEntry{{Vendor: "banyan", ModelSpec: contracts.ModelSpec{
		ID: "banyan-long", Label: "Long", Arg: "banyan-long", Route: contracts.RouteNative,
		ContextWindow: 1_000_000, Hidden: true,
	}, rates: modelRates{input: 5, output: 25, cacheRead: 0.5, cacheWrite: 6.25}}}, nil)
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

func modelsListJSON(entries []CatalogEntry, logins []pendingLogin) (string, error) {
	out, err := json.Marshal(modelsListing{entries: entries, logins: logins})
	return string(out), err
}

func modelsListText(t *testing.T, cliMessages *clitext.Messages, lang i18n.Language, entries []CatalogEntry, logins []pendingLogin) string {
	t.Helper()
	text, err := modelsListing{entries: entries, logins: logins}.RenderText(cliMessages, lang)
	if err != nil {
		t.Fatal(err)
	}
	return text
}
