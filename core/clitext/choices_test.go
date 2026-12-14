package clitext

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestChoicesJoinInEachLanguage(t *testing.T) {
	values := Choices{"en", "fr", "auto"}
	if got := values.Text(i18n.English); got != "en, fr or auto" {
		t.Fatalf("english = %q", got)
	}
	if got := values.Text(i18n.French); got != "en, fr ou auto" {
		t.Fatalf("french = %q", got)
	}
}

func TestEnumerationJoinInEachLanguage(t *testing.T) {
	views := Enumeration{"limits", "cost", "tokens", "compaction"}
	if got := views.Text(i18n.English); got != "limits, cost, tokens and compaction" {
		t.Fatalf("english = %q", got)
	}
	if got := views.Text(i18n.French); got != "limits, cost, tokens et compaction" {
		t.Fatalf("french = %q", got)
	}
}

func TestChoicesOfOneAndNone(t *testing.T) {
	if got := (Choices{"only"}).Text(i18n.English); got != "only" {
		t.Fatalf("one = %q", got)
	}
	if got := (Choices{}).Text(i18n.English); got != "" {
		t.Fatalf("none = %q", got)
	}
}

func TestEveryListParamIsResolvedBeforeRender(t *testing.T) {
	resolved := resolveLists(i18n.French, Params{ParamChoices: Choices{"low", "high"}, ParamName: "x"})
	if resolved[ParamChoices] != "low ou high" || resolved[ParamName] != "x" {
		t.Fatalf("resolved = %v", resolved)
	}
}
