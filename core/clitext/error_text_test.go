package clitext

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	loadStateEnglish = "load state: "
	loadStateFrench  = "chargement de l'état impossible : "
)

func loadStateFailure(messages *Messages, cause string) error {
	return messages.CausedFailure(i18n.English, errors.New(cause), ServeLoadState, nil)
}

type outerWithoutCauseTextError struct{ cause error }

func (outerWithoutCauseTextError) Error() string { return "outer" }

func (e outerWithoutCauseTextError) Unwrap() error { return e.cause }

func TestErrorTextTranslatesInPlace(t *testing.T) {
	messages := NewMessages()
	inner := loadStateFailure(messages, "boom")
	var typedNil *localized.Error
	cases := []struct {
		name       string
		err        error
		french     string
		translated bool
	}{
		{name: "alone", err: inner, french: loadStateFrench + "boom", translated: true},
		{name: "wrapped", err: fmt.Errorf("ctx: %w", inner), french: "ctx: " + loadStateFrench + "boom", translated: true},
		{name: "wrapper that repeats the English text", err: fmt.Errorf("%s: %w", inner.Error(), inner), french: loadStateEnglish + "boom: " + loadStateFrench + "boom", translated: true},
		{name: "two siblings", err: fmt.Errorf("%w: %w", inner, loadStateFailure(messages, "second")), french: loadStateFrench + "boom: " + loadStateFrench + "second", translated: true},
		{name: "joined with a plain error", err: errors.Join(inner, errors.New("close")), french: loadStateFrench + "boom\nclose", translated: true},
		{name: "joined with a typed nil", err: errors.Join(fmt.Errorf("a: %w", inner), typedNil), french: "a: " + loadStateFrench + "boom\n<nil>", translated: true},
		{name: "after a typed nil in a nested join", err: errors.Join(errors.New("a"), errors.Join(typedNil, inner)), french: "a\n<nil>\n" + loadStateFrench + "boom", translated: true},
		{name: "wrapper that hides its cause", err: outerWithoutCauseTextError{cause: inner}, french: "outer", translated: true},
		{name: "plain", err: errors.New("plain"), french: "plain"},
		{name: "typed nil", err: typedNil, french: "<nil>"},
		{name: "nil", err: nil, french: ""},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got, translated := messages.ErrorText(i18n.French, tt.err)
			if got != tt.french || translated != tt.translated {
				t.Fatalf("ErrorText = %q, %t, want %q, %t", got, translated, tt.french, tt.translated)
			}
			if tt.err == nil {
				return
			}
			if english, _ := messages.ErrorText(i18n.English, tt.err); english != fmt.Sprint(tt.err) {
				t.Fatalf("ErrorText in English = %q, want the text of the error %q", english, tt.err)
			}
		})
	}
}

func TestCausedFailureKeepsItsCauseAndTranslatesBothLevels(t *testing.T) {
	messages := NewMessages()
	cause := errors.New("disque plein")
	inner := messages.CausedFailure(i18n.English, cause, ServeLoadState, nil)
	err := messages.CausedFailure(i18n.English, inner, WarnSessionStart, Params{ParamName: "digest"})
	if !errors.Is(err, cause) {
		t.Fatalf("%v lost its cause", err)
	}
	french, _ := messages.ErrorText(i18n.French, err)
	if want := `herrscher serve : session "digest" : chargement de l'état impossible : disque plein`; french != want {
		t.Fatalf("ErrorText = %q, want %q", french, want)
	}
}

func TestCausedTextWithoutACauseAddsNoDetail(t *testing.T) {
	messages := NewMessages()
	if got, want := messages.CausedText(i18n.French, nil, ServeLoadState, nil), messages.For(i18n.French).Text(ServeLoadState, nil); got != want {
		t.Fatalf("CausedText = %q, want %q", got, want)
	}
}
