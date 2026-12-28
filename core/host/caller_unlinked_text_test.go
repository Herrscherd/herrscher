package host

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestAnUnlinkedCallerIsToldInFrench(t *testing.T) {
	want := "votre identité n'est liée à aucune personne et ne vous donne aucun droit sur un projet"
	french := errortext.Localize(clitext.NewMessages(), i18n.French, authz.ErrCallerUnlinked)
	if french.Error() != want {
		t.Fatalf("french = %q, want %q", french.Error(), want)
	}
}
