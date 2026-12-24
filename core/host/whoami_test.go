package host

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

func TestWhoamiReportNamesEveryKeyAndItsSource(t *testing.T) {
	sessionforgetest.RegisterForge(t, connectorstest.New(t, sessionforgetest.ForgeKind))
	got := whoamiEnglish(identity.Identity{Name: "Jane Doe", Email: "jane@example.com", Handle: "janedoe"})
	for _, want := range []string{
		"name      Jane Doe         (git config user.name)",
		"email     jane@example.com (git config user.email)",
		"testforge janedoe          (git config testforge.user)",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("whoamiReport is missing %q:\n%s", want, got)
		}
	}
}

func TestWhoamiReportShowsAnUnsetKey(t *testing.T) {
	sessionforgetest.RegisterForge(t, connectorstest.New(t, sessionforgetest.ForgeKind))
	got := whoamiEnglish(identity.Identity{Name: "Jane Doe"})
	if !strings.Contains(got, "(git config testforge.user, unset)") {
		t.Fatalf("whoamiReport does not mark testforge unset:\n%s", got)
	}
	if !strings.Contains(got, "testforge -") {
		t.Fatalf("whoamiReport does not show a hyphen for the unset value:\n%s", got)
	}
}

func TestWhoamiReportOnSilence(t *testing.T) {
	got := whoamiEnglish(identity.Identity{})
	if !strings.Contains(got, "git has nothing to say about you here") {
		t.Fatalf("whoamiReport does not name the silence:\n%s", got)
	}
	if !strings.Contains(got, "git config --global user.name") {
		t.Fatalf("whoamiReport does not say how to fix the silence:\n%s", got)
	}
}

func TestWhoamiReportAlignsAnAccentedName(t *testing.T) {
	sessionforgetest.RegisterForge(t, connectorstest.New(t, sessionforgetest.ForgeKind))
	got := whoamiEnglish(identity.Identity{Name: "Léo Sauvage", Email: "leo@example.com", Handle: "leo"})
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

func whoamiEnglish(who identity.Identity) string {
	return whoamiReport(clitext.NewMessages(), i18n.English, who)
}

func TestWhoamiEmptyReportIsTranslated(t *testing.T) {
	t.Parallel()
	messages := clitext.NewMessages()
	english := whoamiReport(messages, i18n.English, identity.Identity{})
	if want := "git has nothing to say about you here.\nSet it with: " + whoamiSetCommand; english != want {
		t.Fatalf("english report = %q, want %q", english, want)
	}
	french := whoamiReport(messages, i18n.French, identity.Identity{})
	if want := "git n'a rien à dire sur vous ici.\nDéfinissez-le avec : " + whoamiSetCommand; french != want {
		t.Fatalf("french report = %q, want %q", french, want)
	}
}
