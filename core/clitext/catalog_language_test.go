package clitext

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"
)

func TestEnglishCatalogDescribesItsMessagesInEnglish(t *testing.T) {
	source, err := Locales()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := fs.ReadFile(source, "en.json")
	if err != nil {
		t.Fatal(err)
	}
	var entries []struct {
		ID          string `json:"id"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("the English catalog holds no message")
	}
	for _, entry := range entries {
		if readsLikeFrench(entry.Description) {
			t.Errorf("%s: description %q is not in English", entry.ID, entry.Description)
		}
	}
}

func readsLikeFrench(text string) bool {
	if strings.ContainsAny(text, "àâçéèêëîïôûùüÿœ") {
		return true
	}
	frenchWords := map[string]bool{"le": true, "la": true, "les": true, "un": true, "une": true, "des": true, "du": true, "de": true, "est": true, "pas": true, "sans": true, "pour": true, "dans": true, "qui": true}
	for word := range strings.FieldsSeq(strings.ToLower(text)) {
		if frenchWords[strings.Trim(word, ".,;:")] {
			return true
		}
	}
	return false
}
