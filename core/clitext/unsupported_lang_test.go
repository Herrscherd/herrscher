package clitext

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestUnsupportedLangPhraseListsTheCodesInItsOwnLanguage(t *testing.T) {
	params := Params{ParamLang: "klingon", ParamChoices: "en, fr, auto"}
	tests := []struct {
		name string
		lang i18n.Language
		want string
		not  string
	}{
		{name: "en", lang: i18n.English, want: `unsupported language "klingon", use one of: en, fr, auto`, not: " or "},
		{name: "fr", lang: i18n.French, want: "langue non prise en charge « klingon », utilisez l'un de : en, fr, auto", not: " ou "},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Text(tc.lang, HostErrUnsupportedLang, params)
			if err != nil {
				t.Fatalf("Text error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("Text = %q, want %q", got, tc.want)
			}
			if strings.Contains(got, tc.not) {
				t.Fatalf("Text = %q, must not join codes with %q", got, tc.not)
			}
		})
	}
}
