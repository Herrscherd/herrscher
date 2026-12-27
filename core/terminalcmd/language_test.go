package terminalcmd

import (
	"context"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/language"
)

func envValues(environ []string, name string) []string {
	var values []string
	for _, pair := range environ {
		if value, found := strings.CutPrefix(pair, name+"="); found {
			values = append(values, value)
		}
	}
	return values
}

func TestTheSetupChildRendersInTheLanguageOfItsCallerWhenTheDaemonIsInAnother(t *testing.T) {
	t.Setenv(language.EnvVar, "en")
	ctx := clitext.WithCallerLanguage(context.Background(), "fr")
	command, err := setupCheckVerb().child(ctx, "herrscher", contracts.Input{})
	if err != nil {
		t.Fatal(err)
	}
	if got := envValues(command.Env, language.EnvVar); !slices.Equal(got, []string{"fr"}) {
		t.Fatalf("child %s = %v, want exactly the caller language fr", language.EnvVar, got)
	}
}

func TestTheSetupChildRendersInEnglishWhenTheCallerIsEnglishAndTheDaemonIsNot(t *testing.T) {
	t.Setenv(language.EnvVar, "fr")
	ctx := clitext.WithCallerLanguage(context.Background(), "en")
	command, err := setupCheckVerb().child(ctx, "herrscher", contracts.Input{})
	if err != nil {
		t.Fatal(err)
	}
	if got := envValues(command.Env, language.EnvVar); !slices.Equal(got, []string{"en"}) {
		t.Fatalf("child %s = %v, want exactly the caller language en", language.EnvVar, got)
	}
}

func TestTheSetupChildKeepsTheDaemonLanguageWithoutACallerLanguage(t *testing.T) {
	t.Setenv(language.EnvVar, "fr")
	command, err := setupCheckVerb().child(context.Background(), "herrscher", contracts.Input{})
	if err != nil {
		t.Fatal(err)
	}
	if got := envValues(command.Env, language.EnvVar); !slices.Equal(got, []string{"fr"}) {
		t.Fatalf("child %s = %v, want the daemon language fr unchanged", language.EnvVar, got)
	}
}
