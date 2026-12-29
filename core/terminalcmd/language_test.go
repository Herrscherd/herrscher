package terminalcmd

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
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
	t.Setenv(i18n.OperatorLanguageEnv, "en")
	ctx := clitext.WithCallerLanguage(context.Background(), "fr")
	cmd, err := setupCheckVerb().child(ctx, "herrscher", command.Input{})
	if err != nil {
		t.Fatal(err)
	}
	if got := envValues(cmd.Env, i18n.OperatorLanguageEnv); !slices.Equal(got, []string{"fr"}) {
		t.Fatalf("child %s = %v, want exactly the caller language fr", i18n.OperatorLanguageEnv, got)
	}
}

func TestTheSetupChildRendersInEnglishWhenTheCallerIsEnglishAndTheDaemonIsNot(t *testing.T) {
	t.Setenv(i18n.OperatorLanguageEnv, "fr")
	ctx := clitext.WithCallerLanguage(context.Background(), "en")
	cmd, err := setupCheckVerb().child(ctx, "herrscher", command.Input{})
	if err != nil {
		t.Fatal(err)
	}
	if got := envValues(cmd.Env, i18n.OperatorLanguageEnv); !slices.Equal(got, []string{"en"}) {
		t.Fatalf("child %s = %v, want exactly the caller language en", i18n.OperatorLanguageEnv, got)
	}
}

func TestTheSetupChildKeepsTheDaemonLanguageWithoutACallerLanguage(t *testing.T) {
	t.Setenv(i18n.OperatorLanguageEnv, "fr")
	cmd, err := setupCheckVerb().child(context.Background(), "herrscher", command.Input{})
	if err != nil {
		t.Fatal(err)
	}
	if got := envValues(cmd.Env, i18n.OperatorLanguageEnv); !slices.Equal(got, []string{"fr"}) {
		t.Fatalf("child %s = %v, want the daemon language fr unchanged", i18n.OperatorLanguageEnv, got)
	}
}
