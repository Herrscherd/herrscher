package mcprelay

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

func TestRelayFailuresReachTheProviderInItsLanguage(t *testing.T) {
	cases := []struct {
		name string
		err  error
		lang i18n.Language
		want string
	}{
		{name: "stalled in french", err: ErrStalled, lang: i18n.French, want: "le serveur MCP a cessé de répondre"},
		{name: "stalled in english", err: ErrStalled, lang: i18n.English, want: "the MCP server stopped answering"},
		{name: "status in french keeps the status", err: &failureError{kind: ErrStatus, cause: localized.CauseError("502 Bad Gateway")}, lang: i18n.French, want: "le serveur MCP a répondu par une erreur HTTP : 502 Bad Gateway"},
		{name: "status in english keeps the status", err: &failureError{kind: ErrStatus, cause: localized.CauseError("502 Bad Gateway")}, lang: i18n.English, want: "the MCP server answered with an HTTP error: 502 Bad Gateway"},
		{name: "unreachable in french keeps the cause", err: &failureError{kind: ErrUnreachable, cause: errors.New("dial refused")}, lang: i18n.French, want: "le serveur MCP est injoignable : dial refused"},
		{name: "unparsable in french", err: &failureError{kind: ErrUnparsable, cause: errors.New("invalid character")}, lang: i18n.French, want: "la requête n'est pas du JSON valide : invalid character"},
		{name: "redirects in french", err: ErrTooManyRedirects, lang: i18n.French, want: "le serveur MCP a redirigé trop de fois"},
		{name: "insecure redirect in french", err: ErrInsecureRedirect, lang: i18n.French, want: "le serveur MCP a redirigé le jeton vers une adresse non https"},
		{name: "unknown error keeps its text", err: errors.New("boom"), lang: i18n.French, want: "boom"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := clitext.NewMessages().ErrorText(tc.lang, tc.err)
			if got != tc.want {
				t.Fatalf("failure = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestARelayFailureKeepsItsKindAndItsCause(t *testing.T) {
	cause := errors.New("dial refused")
	err := &failureError{kind: ErrUnreachable, cause: cause}
	if !errors.Is(err, ErrUnreachable) || !errors.Is(err, cause) {
		t.Fatalf("failure = %v, want its kind and its cause kept", err)
	}
	if err.Error() != "the MCP server could not be reached: dial refused" {
		t.Fatalf("failure = %q, want the kind then the cause", err)
	}
}
