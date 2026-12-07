package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestAnUnheldLevelNamesTheMissingLevelInBothLanguages(t *testing.T) {
	err := &levelUnheldError{verb: "drive write", level: "écrire", resource: "dossier"}
	french := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.French, err)
	if want := "herrscher : drive write demande le niveau « écrire » sur la ressource dossier, que l'instance ne vous accorde pas : demandez-le à l'opérateur"; french.Error() != want {
		t.Fatalf("french = %q, want %q", french.Error(), want)
	}
	english := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.English, err)
	if want := `herrscher: drive write needs the level "écrire" on the dossier resource, which the instance does not grant you: ask the operator for it`; english.Error() != want {
		t.Fatalf("english = %q, want %q", english.Error(), want)
	}
	if !errors.Is(french, err) {
		t.Fatal("the localized error lost the level it names")
	}
}
