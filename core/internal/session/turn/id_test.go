package turn_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
)

func TestASuppliedTurnIDIsKeptExactly(t *testing.T) {
	const supplied = "request-01_alpha.beta~v2"
	got, err := turn.ParseID(supplied)
	if err != nil {
		t.Fatal(err)
	}
	if got != supplied {
		t.Fatalf("turn id = %q, want exact %q", got, supplied)
	}
}

func TestGeneratedTurnIDsAreDistinctAndAcceptedAsSupplied(t *testing.T) {
	first, second := turn.NewID(), turn.NewID()
	if first == "" || second == "" || first == second {
		t.Fatalf("generated ids = %q, %q; want non-empty distinct values", first, second)
	}
	if got, err := turn.ParseID(first); err != nil || got != first {
		t.Fatalf("generated id is not accepted as safe: got=%q err=%v", got, err)
	}
}

func TestAnUnsafeTurnIDIsRefusedInTheLanguageOfTheCaller(t *testing.T) {
	cases := map[string]struct{ value, french string }{
		"empty":         {"", "turn-id invalide : ne doit pas être vide"},
		"blank":         {" \t ", "turn-id invalide : ne doit pas être vide"},
		"space":         {"two words", "turn-id invalide : contient le caractère ' ' non autorisé"},
		"slash":         {"turn/one", "turn-id invalide : contient le caractère '/' non autorisé"},
		"command flag":  {"--other", "turn-id invalide : ne doit pas ressembler à un drapeau de commande"},
		"one byte over": {strings.Repeat("a", 129), "turn-id invalide : 128 octets au plus"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := turn.ParseID(tc.value)
			if _, typed := errors.AsType[*turn.IDError](err); !typed {
				t.Fatalf("error = %T %v, want *turn.IDError", err, err)
			}
			if !strings.Contains(err.Error(), "turn-id") {
				t.Fatalf("error %q does not name turn-id", err)
			}
			if french, _ := clitext.NewMessages().ErrorText(i18n.French, err); french != tc.french {
				t.Fatalf("french = %q, want %q", french, tc.french)
			}
		})
	}
}

func TestTheLongestTurnIDIsAccepted(t *testing.T) {
	if _, err := turn.ParseID(strings.Repeat("a", 128)); err != nil {
		t.Fatal(err)
	}
}
