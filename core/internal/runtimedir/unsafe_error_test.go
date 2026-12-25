package runtimedir

import (
	"os"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestAnUnsafeDirectorySaysWhatToDoInTheLanguageOfThePerson(t *testing.T) {
	const dir = "/run/user/1000/herrscher"
	messages := clitext.NewMessages()
	for name, tc := range map[string]struct {
		unsafe UnsafeError
		remedy string
	}{
		"symlink":       {UnsafeError{Path: dir, Kind: KindSymlink}, "c'est un lien symbolique"},
		"foreign owner": {UnsafeError{Path: dir, Kind: KindForeignOwner}, "un autre compte l'a créé"},
		"open access":   {UnsafeError{Path: dir, Kind: KindOpenAccess}, "chmod 700 " + dir},
		"not a dir":     {UnsafeError{Path: dir, Kind: KindNotDir}, "ce n'est pas un répertoire"},
		"other":         {UnsafeError{Path: dir, Kind: KindOther, Cause: os.ErrPermission}, os.ErrPermission.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			text, translated := messages.ErrorText(i18n.French, &tc.unsafe)
			if !translated || !strings.Contains(text, dir) || !strings.Contains(text, tc.remedy) {
				t.Fatalf("text = %q, want it to name %s and say %q", text, dir, tc.remedy)
			}
		})
	}
}
