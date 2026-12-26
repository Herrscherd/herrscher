package modelcmd

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

const (
	factsFastKey  = "acme.model.fast"
	factsCoderKey = "acme.role.coder"
)

func factsMessages(t *testing.T) *clitext.Messages {
	t.Helper()
	catalog := map[string]fs.FS{"acme": fstest.MapFS{
		"en.json": {Data: []byte(`[` +
			`{"id":"acme.model.fast","description":"Fast","other":"Fast model for quick answers"},` +
			`{"id":"acme.role.coder","description":"Role","other":"Coder"}]`)},
		"fr.json": {Data: []byte(`[` +
			`{"id":"acme.model.fast","description":"Rapide","other":"Modèle rapide pour les réponses courtes"},` +
			`{"id":"acme.role.coder","description":"Rôle","other":"Codeur"}]`)},
	}}
	messages, err := clitext.MessagesWithCatalogs(catalog)
	if err != nil {
		t.Fatalf("MessagesWithCatalogs: %v", err)
	}
	return messages
}

func declaredEntry() modelcatalog.Entry {
	return modelcatalog.Entry{
		Vendor: "acme",
		Maker:  "Acme",
		Access: string(contracts.AccessSubscription),
		ModelSpec: contracts.ModelSpec{
			ID: "acme-fast", Label: "Acme Fast", Arg: "acme-fast", Route: contracts.RouteNative,
			Description: factsFastKey, Role: factsCoderKey,
		},
	}
}

func listingJSON(t *testing.T, listing modelsListing) map[string]any {
	t.Helper()
	raw, err := json.Marshal(listing)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	var got struct {
		Models []map[string]any `json:"models"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, raw)
	}
	if len(got.Models) != 1 {
		t.Fatalf("got %d models, want 1: %s", len(got.Models), raw)
	}
	return got.Models[0]
}

func TestModelsListJSONTranslatesTheFactsInFrench(t *testing.T) {
	model := listingJSON(t, modelsListing{entries: []modelcatalog.Entry{declaredEntry()}, messages: factsMessages(t), lang: i18n.French})
	want := map[string]string{
		"maker":       "Acme",
		"access":      string(contracts.AccessSubscription),
		"description": "Modèle rapide pour les réponses courtes",
		"role":        "Codeur",
	}
	for field, value := range want {
		if model[field] != value {
			t.Fatalf("%s = %v in French, want %q", field, model[field], value)
		}
	}
}

func TestModelsListJSONTranslatesTheFactsInEnglish(t *testing.T) {
	model := listingJSON(t, modelsListing{entries: []modelcatalog.Entry{declaredEntry()}, messages: factsMessages(t), lang: i18n.English})
	want := map[string]string{
		"description": "Fast model for quick answers",
		"role":        "Coder",
	}
	for field, value := range want {
		if model[field] != value {
			t.Fatalf("%s = %v in English, want %q", field, model[field], value)
		}
	}
}

func TestModelsListJSONOmitsTheFactsWhenNothingIsDeclared(t *testing.T) {
	bare := modelcatalog.Entry{Vendor: "acme", ModelSpec: contracts.ModelSpec{ID: "acme-fast", Label: "Acme Fast", Arg: "acme-fast", Route: contracts.RouteNative}}
	model := listingJSON(t, modelsListing{entries: []modelcatalog.Entry{bare}, messages: factsMessages(t), lang: i18n.French})
	for _, field := range []string{"maker", "access", "description", "role"} {
		if _, present := model[field]; present {
			t.Fatalf("field %s present although nothing is declared: %v", field, model)
		}
	}
}

func TestModelsListJSONWithoutMessagesLeavesTextsEmpty(t *testing.T) {
	model := listingJSON(t, modelsListing{entries: []modelcatalog.Entry{declaredEntry()}, lang: i18n.French})
	raw, err := json.Marshal(model)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "acme.") {
		t.Fatalf("raw key leaked without a catalog: %s", raw)
	}
	for _, field := range []string{"description", "role"} {
		if _, present := model[field]; present {
			t.Fatalf("%s served without a catalog: %v", field, model)
		}
	}
}
