package provision_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
)

func TestARefusedSessionIsNamedInEachLanguage(t *testing.T) {
	for _, tc := range []struct {
		lang i18n.Language
		want string
	}{
		{lang: i18n.English, want: `provision the MCP servers of session "demo": boom`},
		{lang: i18n.French, want: `provisionnement des serveurs MCP de la session "demo" : boom`},
	} {
		t.Run(tc.lang.String(), func(t *testing.T) {
			_, err := newBench(t, "").desk().Provision(t.Context(), provision.Request{
				Session:       provision.Session{Name: "demo", Folder: t.TempDir()},
				AsksApprovals: true,
				Launch: func(context.Context, agent.Agent) (provision.Launch, error) {
					return provision.Launch{}, errors.New("boom")
				},
			})
			requireText(t, tc.lang, err, tc.want)
		})
	}
}

func TestAnUnknownAgentIsRefused(t *testing.T) {
	_, err := newBench(t, "").desk().Provision(t.Context(), provision.Request{Session: provision.Session{Name: "demo", Agent: "ghost", Folder: t.TempDir()}, Launch: launchingBanyan})
	if unknown, ok := errors.AsType[*provision.UnknownAgentError](err); !ok || unknown.Name != "ghost" {
		t.Fatalf("Provision = %v, want the unknown agent named", err)
	}
}

func TestASessionWithoutFolderIsGivenNothing(t *testing.T) {
	outcome, err := newBench(t, "").desk().Provision(t.Context(), provision.Request{Session: provision.Session{Name: "demo"}, AsksApprovals: true})
	if err != nil || outcome.HookErr != nil || outcome.Selection.Applied {
		t.Fatalf("Provision = %+v, %v, want nothing done", outcome, err)
	}
}

func TestASetThatCouldNotBePutBackNamesEveryFailure(t *testing.T) {
	err := &provision.RollbackError{
		Cause: errors.Join(
			&provision.RefreshError{Session: "s1", Err: &agent.HandEditedError{Path: ".banyan/settings.json"}},
			&provision.RefreshError{Session: "s2", Err: errors.New("disk full")},
		),
		Rollback: io.ErrUnexpectedEOF,
	}
	for lang, wants := range map[i18n.Language][]string{
		i18n.English: {"could not be put back", ".banyan/settings.json", "s2", "disk full", "Putting it back failed too", "unexpected EOF", "turn off and on again"},
		i18n.French:  {"n'a pas pu être réinstallé", ".banyan/settings.json", "s2", "disk full", "La réinstallation a aussi échoué", "unexpected EOF", "désactive puis réactive"},
	} {
		for _, want := range wants {
			requireText(t, lang, err, want)
		}
	}
}

func TestEverySessionThatKeptItsFormerServersIsNamed(t *testing.T) {
	err := errors.Join(
		&provision.RefreshError{Session: "s1", Err: &agent.HandEditedError{Path: ".banyan/settings.json"}},
		&provision.RefreshError{Session: "s2", Err: errors.New("disk full")},
	)
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		for _, want := range []string{"s1", ".banyan/settings.json", "s2", "disk full"} {
			requireText(t, lang, err, want)
		}
	}
}

func requireText(t *testing.T, lang i18n.Language, err error, want string) {
	t.Helper()
	if text, _ := clitext.NewMessages().ErrorText(lang, err); !strings.Contains(text, want) {
		t.Fatalf("refusal in %s = %q, want it to carry %q", lang, text, want)
	}
}
