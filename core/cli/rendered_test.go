package cli

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestRenderedJSONDoesNotCallTheTextFunction(t *testing.T) {
	calls := 0
	res := Rendered(map[string]int{"n": 1}, func(*clitext.Messages, i18n.Language) (string, error) {
		calls++
		return "texte", nil
	})
	out, err := Render(clitext.NewMessages(), res, nil, true, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	if out != `{"n":1}` {
		t.Fatalf("JSON = %q", out)
	}
	if calls != 0 {
		t.Fatalf("la fonction texte a été appelée %d fois en JSON", calls)
	}
}

func TestRenderedTextCallsTheTextFunctionOnce(t *testing.T) {
	calls := 0
	res := Rendered(map[string]int{"n": 1}, func(*clitext.Messages, i18n.Language) (string, error) {
		calls++
		return "texte", nil
	})
	out, err := Render(clitext.NewMessages(), res, nil, false, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	if out != "texte" {
		t.Fatalf("texte = %q", out)
	}
	if calls != 1 {
		t.Fatalf("la fonction texte a été appelée %d fois en texte", calls)
	}
}
