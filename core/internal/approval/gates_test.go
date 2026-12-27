package approval

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

const silentWhy = "the agent exposes no permission hook"

func everyCallGated(string) error { return nil }

func noCallGated(string) error { return localized.CauseError(silentWhy) }

func TestCheckWorkerHoldsAGatedModeOnlyWhereTheCallsAreGated(t *testing.T) {
	for _, mode := range []string{"ask", "accept-edits", "plan", "auto", "strict", "smart"} {
		if err := Gates(everyCallGated).CheckWorker("w", "banyan", mode); err != nil {
			t.Fatalf("a gated vendor refused %s: %v", mode, err)
		}
		if _, refused := errors.AsType[*UnheldModeError](Gates(noCallGated).CheckWorker("w", "cypress", mode)); !refused {
			t.Fatalf("an ungated vendor accepted %s", mode)
		}
	}
	if err := Gates(noCallGated).CheckWorker("w", "cypress", "bypass"); err != nil {
		t.Fatalf("bypass gates nothing, so an ungated vendor holds it: %v", err)
	}
}

func TestCheckSessionRefusesOnlyPlanWhereTheCallsAreUngated(t *testing.T) {
	for _, mode := range ModeNames() {
		if err := Gates(everyCallGated).CheckSession("s", "banyan", mode); err != nil {
			t.Fatalf("a gated vendor refused %s: %v", mode, err)
		}
		err := Gates(noCallGated).CheckSession("s", "cypress", mode)
		if _, refused := errors.AsType[*UnheldModeError](err); refused != (mode == "plan") {
			t.Fatalf("an ungated vendor given %s answered %v", mode, err)
		}
	}
}

func TestGatesRefuseAnUnknownMode(t *testing.T) {
	gates := Gates(everyCallGated)
	for name, err := range map[string]error{
		"mode":    gates.CheckMode("nonsense"),
		"session": gates.CheckSession("s", "banyan", "nonsense"),
		"worker":  gates.CheckWorker("w", "banyan", "nonsense"),
	} {
		if unknown, refused := errors.AsType[*UnknownModeError](err); !refused || unknown.Mode != "nonsense" {
			t.Fatalf("%s: got %v, want UnknownModeError", name, err)
		}
	}
}

func TestARefusedModeSaysWhyInTheLanguageOfItsReader(t *testing.T) {
	messages := clitext.NewMessages()
	for _, tc := range []struct {
		name, vendor, english, french string
		why                           error
	}{
		{
			"the backend says why", "cypress",
			"session w cannot run in ask mode: cypress cannot enforce it (" + silentWhy + "), so the mode would not hold; choose another mode",
			"la session w ne peut pas tourner en mode ask : cypress ne peut pas l'appliquer (" + silentWhy + "), le mode ne tiendrait pas ; choisis un autre mode",
			localized.CauseError(silentWhy),
		},
		{
			"no backend is named", "",
			"session w cannot run in ask mode: this backend cannot enforce it (no backend is named on this session, so nothing here can say what it enforces), so the mode would not hold; choose another mode",
			"la session w ne peut pas tourner en mode ask : ce fournisseur ne peut pas l'appliquer (aucun fournisseur n'est nommé sur cette session, rien ici ne peut donc dire ce qu'il applique), le mode ne tiendrait pas ; choisis un autre mode",
			ErrBackendUnnamed,
		},
		{
			"the backend is not there", "ginkgo",
			"session w cannot run in ask mode: ginkgo cannot enforce it (no backend named ginkgo is compiled into this daemon), so the mode would not hold; choose another mode",
			"la session w ne peut pas tourner en mode ask : ginkgo ne peut pas l'appliquer (aucun fournisseur nommé ginkgo n'est compilé dans ce démon), le mode ne tiendrait pas ; choisis un autre mode",
			&UnknownBackendError{Vendor: "ginkgo"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := Gates(func(string) error { return tc.why }).CheckWorker("w", tc.vendor, "ask")
			if err == nil || err.Error() != tc.english {
				t.Fatalf("refusal = %v, want %q", err, tc.english)
			}
			if got, _ := messages.ErrorText(i18n.French, err); got != tc.french {
				t.Fatalf("refusal = %q, want %q", got, tc.french)
			}
			if !errors.Is(err, tc.why) {
				t.Fatalf("refusal %v must keep its reason", err)
			}
		})
	}
}

func TestAModeTheHookDidNotWriteIsToldInTheLanguageOfItsReader(t *testing.T) {
	messages := clitext.NewMessages()
	refused := &HookError{Note: "read-only home"}
	if refused.Error() != "read-only home" {
		t.Fatalf("logged as %q, want what the hook said", refused.Error())
	}
	english, known := messages.ErrorText(i18n.English, refused)
	french, _ := messages.ErrorText(i18n.French, refused)
	if !known || english == refused.Note || english == french {
		t.Fatalf("told %q in English and %q in French, want two texts of the catalogue", english, french)
	}
}
