package host

import (
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func effortPlugins() []contracts.Plugin {
	return []contracts.Plugin{servingPlugin(
		"alpha",
		contracts.ModelSpec{ID: "a-thinks", Label: "thinks", Arg: "at", Efforts: []string{"low", "high"}, Route: contracts.RouteNative},
		contracts.ModelSpec{ID: "a-plain", Label: "plain", Arg: "ap", Route: contracts.RouteNative},
	)}
}

func TestEffortMustBeOneTheModelOffers(t *testing.T) {
	plugins := effortPlugins()
	if err := validateEffortWith(plugins, contracts.PolicyAll, servedSources(t, effortPlugins()), "alpha", "a-thinks", "high"); err != nil {
		t.Fatalf("an offered effort must pass: %v", err)
	}
	err := validateEffortWith(plugins, contracts.PolicyAll, servedSources(t, effortPlugins()), "alpha", "a-thinks", "max")
	var unsupported *unsupportedEffortError
	if !errors.As(err, &unsupported) {
		t.Fatalf("an effort the model does not offer must be refused, got %v", err)
	}
	if !strings.Contains(err.Error(), "offered: low or high") {
		t.Fatalf("the refusal must name the efforts offered, got %q", err)
	}
}

func TestEffortRefusedOnAModelWithNoEffortLevel(t *testing.T) {
	err := validateEffortWith(effortPlugins(), contracts.PolicyAll, servedSources(t, effortPlugins()), "alpha", "a-plain", "low")
	var unsupported *unsupportedEffortError
	if !errors.As(err, &unsupported) || len(unsupported.Offered) != 0 {
		t.Fatalf("a model with no efforts must refuse --effort, got %v", err)
	}
}

func TestEffortNeedsAModelToBeChecked(t *testing.T) {
	err := validateEffortWith(effortPlugins(), contracts.PolicyAll, servedSources(t, effortPlugins()), "", "", "high")
	var needs *effortNeedsModelError
	if !errors.As(err, &needs) {
		t.Fatalf("an effort with no model must be refused, got %v", err)
	}
}

func TestEffortRefusedWhenTheCommandAlreadySetsOne(t *testing.T) {
	err := validateEffortWith(effortPlugins(), contracts.PolicyAll, servedSources(t, effortPlugins()), "tool --effort low", "a-thinks", "high")
	var set *effortAlreadySetError
	if !errors.As(err, &set) {
		t.Fatalf("an effort on a command that already sets one must be refused, got %v", err)
	}
}

func TestEffortErrorsAreLocalizedInBothLanguages(t *testing.T) {
	messages := clitext.NewMessages()
	cases := []error{
		&unsupportedEffortError{Model: "a-thinks", Effort: "max", Offered: []string{"low", "high"}},
		&unsupportedEffortError{Model: "a-plain", Effort: "low"},
		&effortNeedsModelError{Effort: "high"},
		&effortAlreadySetError{},
	}
	for _, err := range cases {
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			if text, found := messages.ErrorText(lang, err); !found || text == "" || strings.Contains(text, "model.effort") {
				t.Fatalf("%T renders %q in %v, want a localized text", err, text, lang)
			}
		}
	}
}
