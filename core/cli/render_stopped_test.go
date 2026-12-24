package cli

import (
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

type stopValue struct {
	Name string `json:"name"`
}

func stopResult(text func(*clitext.Messages, i18n.Language) (string, error)) contracts.Result {
	return Rendered(stopValue{Name: "build1"}, text)
}

func TestRenderStoppedPrintsTheValueAsJSONWhenJSONIsAsked(t *testing.T) {
	t.Parallel()
	err := Stopped(errors.New("boom"), stopResult(func(*clitext.Messages, i18n.Language) (string, error) { return "texte", nil }))
	_, shown := Render(clitext.NewMessages(), contracts.Result{}, err, true, i18n.English)
	if got := PartialOutputOf(shown); got != `{"name":"build1"}` {
		t.Fatalf("a stopped command must print its value as JSON, got %q", got)
	}
	if shown.Error() != "boom" {
		t.Fatalf("the stop must keep its cause, got %q", shown.Error())
	}
}

func TestRenderStoppedPrintsTheTextInTheCallerLanguage(t *testing.T) {
	t.Parallel()
	text := func(_ *clitext.Messages, lang i18n.Language) (string, error) {
		if lang == i18n.French {
			return "en français", nil
		}
		return "in english", nil
	}
	err := Stopped(errors.New("boom"), stopResult(text))
	_, shown := Render(clitext.NewMessages(), contracts.Result{}, err, false, i18n.French)
	if got := PartialOutputOf(shown); got != "en français" {
		t.Fatalf("a stopped command must print its text in the caller language, got %q", got)
	}
}

func TestRenderStoppedKeepsTheCauseWhenItsFormattingFails(t *testing.T) {
	t.Parallel()
	cause := errors.New("boom")
	formatting := errors.New("mise en forme")
	err := Stopped(cause, stopResult(func(*clitext.Messages, i18n.Language) (string, error) { return "", formatting }))
	_, shown := Render(clitext.NewMessages(), contracts.Result{}, err, false, i18n.English)
	if !errors.Is(shown, cause) || !errors.Is(shown, formatting) {
		t.Fatalf("a failed formatting must keep both the cause and its own error, got %v", shown)
	}
	if got := PartialOutputOf(shown); got != "" {
		t.Fatalf("a failed formatting must not print a partial output, got %q", got)
	}
}

func TestRenderStoppedLocalizesItsKeyedCauseAndKeepsThePartialOutput(t *testing.T) {
	t.Parallel()
	err := Stopped(keyedCauseError{}, contracts.DataResult("partial report"))
	_, shown := Render(clitext.NewMessages(), contracts.Result{}, err, false, i18n.French)
	if !strings.Contains(shown.Error(), "joindre l'hôte en ssh") {
		t.Fatalf("the cause must be localized through the stop, got %q", shown.Error())
	}
	if got := PartialOutputOf(shown); got != "partial report" {
		t.Fatalf("PartialOutputOf = %q, want the partial report", got)
	}
}
