package sessioncmd

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestARefusedWishNamesItsOptionInTheLanguageOfTheOperator(t *testing.T) {
	project := "utilisez un nom sans /, espace ni .."
	for _, tc := range []struct {
		err  error
		want cli.InvalidValueError
	}{
		{&workplace.ProjectNameError{Name: "a/b"}, cli.InvalidValueError{Field: "project", Value: "a/b", Hint: project}},
		{&workplace.RepositoryAloneError{Repository: "alpha"}, cli.InvalidValueError{Field: "repo", Value: "alpha", Hint: "nommez aussi le projet du dépôt"}},
		{&lifecycle.MemoryProjectError{Name: ".."}, cli.InvalidValueError{Field: "memory-project", Value: "..", Hint: project}},
		{&lifecycle.AncestryError{Session: "fresh", Parent: "below"}, cli.InvalidValueError{Field: "parent", Value: "below", Hint: "fresh deviendrait son propre ancêtre"}},
		{&lifecycle.NoChatError{Gateways: "chat"}, cli.InvalidValueError{Field: "gateways", Value: "chat", Hint: "cet accueil n'a pas de passerelle de discussion, une session n'y en prend donc aucune"}},
	} {
		h, _, _, _, _, _ := newStage(t, "")
		h.language = speaking(i18n.French)
		invalid, found := errors.AsType[*cli.InvalidValueError](h.needs().onOption(tc.err))
		if !found || *invalid != tc.want {
			t.Errorf("onOption(%v) = %+v, want %+v", tc.err, invalid, tc.want)
		}
	}
}

func TestAnErrorThatConcernsNoOptionIsKept(t *testing.T) {
	h, _, _, _, _, _ := newStage(t, "")
	if got := h.needs().onOption(errMissingName); !errors.Is(got, errMissingName) {
		t.Fatalf("onOption = %v, want the error untouched", got)
	}
}

func TestSessionCreateExplainsAMalformedOptionInTheLanguageOfTheOperator(t *testing.T) {
	for _, tc := range []struct {
		option, value, hint string
	}{
		{"consolidate-every", "-1", "utilisez un entier positif ou nul"},
		{"lang", "klingon", "utilisez en ou fr"},
		{"memory-project", "a/b", "utilisez un nom sans /, espace ni .."},
	} {
		h, _, _, _, _, st := newStage(t, "")
		h.language = speaking(i18n.French)
		if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
			t.Fatal(err)
		}
		_, err := h.needs().create(localCtx(), args("name", "demo", tc.option, tc.value))
		invalid, found := errors.AsType[*cli.InvalidValueError](err)
		if want := (cli.InvalidValueError{Field: tc.option, Value: tc.value, Hint: tc.hint}); !found || *invalid != want {
			t.Errorf("create --%s %s = %v, want %+v", tc.option, tc.value, err, want)
		}
		assertNoSession(t, st)
	}
}

func TestSessionRenameExplainsAnUnusableNameInTheLanguageOfTheOperator(t *testing.T) {
	h, _, _, _, _, st := newStage(t, "")
	h.language = speaking(i18n.French)
	st.Sessions = []state.Session{{Name: "demo"}}
	_, err := h.needs().rename(localCtx(), args("name", "demo", "to", "///"))
	invalid, found := errors.AsType[*cli.InvalidValueError](err)
	want := "utilisez des lettres, des chiffres, - ou _ (64 au plus, ni /, ni espace, ni ..)"
	if !found || invalid.Hint != want {
		t.Fatalf("rename = %v, want the hint %q", err, want)
	}
}
