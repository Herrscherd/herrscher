package host

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
)

func TestEveryDeclaredHostErrorHasItsTextInEveryLanguage(t *testing.T) {
	messages := clitext.NewMessages()
	for key, fields := range clitext.HostErrorParams() {
		params := clitext.Params{}
		for _, field := range fields {
			params[field] = "x"
		}
		english, err := messages.Text(i18n.English, key, params)
		if err != nil {
			t.Fatalf("%s in english: %v", key, err)
		}
		french, err := messages.Text(i18n.French, key, params)
		if err != nil {
			t.Fatalf("%s in french: %v", key, err)
		}
		if french == "" || french == english {
			t.Errorf("%s: french text %q is not translated", key, french)
		}
	}
}

func TestHostErrorIsWrittenInTheCommandLanguage(t *testing.T) {
	err := fmt.Errorf("session %q %w", "alpha", errNoPendingChoice)
	french := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.French, err)
	if want := `session "alpha" n'a aucun choix en attente`; french.Error() != want {
		t.Fatalf("french = %q, want %q", french.Error(), want)
	}
	if !errors.Is(french, errNoPendingChoice) {
		t.Fatal("the localized error lost its sentinel")
	}
	if english := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.English, err); english.Error() != err.Error() {
		t.Fatalf("english = %q, want %q", english.Error(), err.Error())
	}
}

func TestHostErrorsOutsideTheTableAreUnchanged(t *testing.T) {
	other := errors.New("boom")
	if got := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.French, other); !errors.Is(got, other) || got.Error() != other.Error() {
		t.Fatalf("localizeHostError changed an unknown error into %v", got)
	}
}

func TestRegistryCommandErrorsAreWrittenInTheHostLanguage(t *testing.T) {
	reg, err := NewRegistry(context.Background(), clitext.NewMessages(), NewMessages(), nil, Options{Runtime: testRuntime(t), Instance: IDSetting{Value: "inst"}, StatePath: t.TempDir() + "/s.json", Language: i18n.French})
	if err != nil {
		t.Fatal(err)
	}
	_, err = reg.Dispatch(context.Background(), []string{"role", "revoke"})
	if want := "nommez un principal (voir `role list`)"; err == nil || err.Error() != want {
		t.Fatalf("role revoke error = %v, want %q", err, want)
	}
	if !errors.Is(err, errPrincipalMissing) {
		t.Fatal("the localized registry error lost its sentinel")
	}
}

func TestRegistryErrorsFollowTheLiveOperatorLanguage(t *testing.T) {
	live := newOperatorLanguage(i18n.English)
	reg, err := NewRegistry(context.Background(), clitext.NewMessages(), NewMessages(), nil, Options{Runtime: testRuntime(t), Instance: IDSetting{Value: "inst"}, StatePath: t.TempDir() + "/s.json", Language: i18n.English, live: live})
	if err != nil {
		t.Fatal(err)
	}
	live.set(i18n.French)
	_, err = reg.Dispatch(context.Background(), []string{"role", "revoke"})
	if want := "nommez un principal (voir `role list`)"; err == nil || err.Error() != want {
		t.Fatalf("role revoke error = %v, want %q after the live switch", err, want)
	}
}

func TestUndeclaredVerbIsWrittenInTheCommandLanguage(t *testing.T) {
	err := fmt.Errorf("plugin %q %w", "drive delete", errVerbUndeclared)
	french := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.French, err)
	if want := `plugin "drive delete" ce verbe ne déclare ni ressource ni niveau, donc seul le propriétaire le lance : un verbe de plugin doit déclarer sa ressource et son niveau dans herrscher-contracts avant qu'un rôle autre que propriétaire puisse le lancer`; french.Error() != want {
		t.Fatalf("french = %q, want %q", french.Error(), want)
	}
	if !errors.Is(french, errVerbUndeclared) {
		t.Fatal("the localized error lost its sentinel")
	}
	if english := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.English, err); english.Error() != err.Error() {
		t.Fatalf("english = %q, want %q", english.Error(), err.Error())
	}
}

func TestAPrincipalWithoutASessionIsTold(t *testing.T) {
	err := connectors.ErrUnknownPrincipal
	if english := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.English, err); english.Error() != err.Error() || strings.Contains(english.Error(), "session") {
		t.Fatalf("english = %q, want the principal wording without the word session", english.Error())
	}
	want := "votre identité n'est pas reconnue, aucune connexion de ce connecteur ne vous atteint"
	if french := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.French, err); french.Error() != want {
		t.Fatalf("french = %q, want %q", french.Error(), want)
	}
}

func TestASessionWithoutAPersistedIdentityIsTold(t *testing.T) {
	err := connectors.ErrNoIncarnation
	if english := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.English, err); english.Error() != err.Error() {
		t.Fatalf("english = %q, want %q", english.Error(), err.Error())
	}
	want := "votre session n'a pas d'identité enregistrée dans l'état du démon, elle n'atteint donc aucun connecteur"
	if french := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.French, err); french.Error() != want {
		t.Fatalf("french = %q, want %q", french.Error(), want)
	}
}

func TestTurnIDErrorIsWrittenInTheCommandLanguage(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "empty", value: "", want: "turn-id invalide : ne doit pas être vide"},
		{name: "command flag", value: "--other", want: "turn-id invalide : ne doit pas ressembler à un drapeau de commande"},
		{name: "too long", value: strings.Repeat("a", maxTurnIDLength+1), want: "turn-id invalide : 128 octets au plus"},
		{name: "unsafe character", value: "turn/one", want: "turn-id invalide : contient le caractère '/' non autorisé"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := resolveTurnID(tt.value, true)
			french := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.French, err)
			if french.Error() != tt.want {
				t.Fatalf("french = %q, want %q", french.Error(), tt.want)
			}
		})
	}
}
