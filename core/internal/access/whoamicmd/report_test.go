package whoamicmd

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/identity"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
)

func TestTheReportNamesEveryKeyAndItsSource(t *testing.T) {
	sessionforgetest.RegisterForge(t, connectorstest.New(t, sessionforgetest.ForgeKind))
	got := english(identity.Identity{Name: "Jane Doe", Email: "jane@example.com", Handle: "janedoe"})
	for _, want := range []string{
		"name      Jane Doe         (git config user.name)",
		"email     jane@example.com (git config user.email)",
		"testforge janedoe          (git config testforge.user)",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("the report is missing %q:\n%s", want, got)
		}
	}
}

func TestTheReportShowsAnUnsetKey(t *testing.T) {
	sessionforgetest.RegisterForge(t, connectorstest.New(t, sessionforgetest.ForgeKind))
	got := english(identity.Identity{Name: "Jane Doe"})
	if !strings.Contains(got, "(git config testforge.user, unset)") {
		t.Fatalf("the report does not mark testforge unset:\n%s", got)
	}
	if !strings.Contains(got, "testforge -") {
		t.Fatalf("the report does not show a hyphen for the unset value:\n%s", got)
	}
}

func TestTheReportOnSilence(t *testing.T) {
	got := english(identity.Identity{})
	if !strings.Contains(got, "git has nothing to say about you here") {
		t.Fatalf("the report does not name the silence:\n%s", got)
	}
	if !strings.Contains(got, "git config --global user.name") {
		t.Fatalf("the report does not say how to fix the silence:\n%s", got)
	}
}

func TestTheReportAlignsAnAccentedName(t *testing.T) {
	sessionforgetest.RegisterForge(t, connectorstest.New(t, sessionforgetest.ForgeKind))
	got := english(identity.Identity{Name: "Léo Sauvage", Email: "leo@example.com", Handle: "leo"})
	var col int
	for i, line := range strings.Split(got, "\n") {
		at := strings.Index(line, "(git config ")
		if at < 0 {
			t.Fatalf("line %d has no source annotation: %q", i, line)
		}
		at = utf8.RuneCountInString(line[:at])
		if i == 0 {
			col = at
			continue
		}
		if at != col {
			t.Fatalf("annotation starts at rune %d on line %d, %d on the first:\n%s", at, i, col, got)
		}
	}
}

func english(who identity.Identity) string {
	return gitReport(clitext.NewMessages(), i18n.English, who)
}

func TestTheEmptyReportIsTranslated(t *testing.T) {
	t.Parallel()
	messages := clitext.NewMessages()
	inEnglish := gitReport(messages, i18n.English, identity.Identity{})
	if want := "git has nothing to say about you here.\nSet it with: " + setCommand; inEnglish != want {
		t.Fatalf("english report = %q, want %q", inEnglish, want)
	}
	french := gitReport(messages, i18n.French, identity.Identity{})
	if want := "git n'a rien à dire sur vous ici.\nDéfinissez-le avec : " + setCommand; french != want {
		t.Fatalf("french report = %q, want %q", french, want)
	}
}
