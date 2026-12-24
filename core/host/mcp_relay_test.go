package host

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcprelay"
)

func TestRelayFailuresReachTheProviderInItsLanguage(t *testing.T) {
	cases := []struct {
		name string
		err  error
		lang i18n.Language
		want string
	}{
		{name: "stalled in french", err: mcprelay.ErrStalled, lang: i18n.French, want: "le serveur MCP a cessé de répondre"},
		{name: "stalled in english", err: mcprelay.ErrStalled, lang: i18n.English, want: "the MCP server stopped answering"},
		{name: "status in french keeps the status", err: fmt.Errorf("%w: %s", mcprelay.ErrStatus, "502 Bad Gateway"), lang: i18n.French, want: "le serveur MCP a répondu par une erreur HTTP : 502 Bad Gateway"},
		{name: "status in english keeps the status", err: fmt.Errorf("%w: %s", mcprelay.ErrStatus, "502 Bad Gateway"), lang: i18n.English, want: "the MCP server answered with an HTTP error: 502 Bad Gateway"},
		{name: "unreachable in french keeps the cause", err: fmt.Errorf("%w: %w", mcprelay.ErrUnreachable, errors.New("dial refused")), lang: i18n.French, want: "le serveur MCP est injoignable : dial refused"},
		{name: "unparsable in french", err: fmt.Errorf("%w: %w", mcprelay.ErrUnparsable, errors.New("invalid character")), lang: i18n.French, want: "la requête n'est pas du JSON valide : invalid character"},
		{name: "redirects in french", err: mcprelay.ErrTooManyRedirects, lang: i18n.French, want: "le serveur MCP a redirigé trop de fois"},
		{name: "insecure redirect in french", err: mcprelay.ErrInsecureRedirect, lang: i18n.French, want: "le serveur MCP a redirigé le jeton vers une adresse non https"},
		{name: "unknown error keeps its text", err: errors.New("boom"), lang: i18n.French, want: "boom"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := relayFailureText(clitext.NewMessages(), tc.lang, tc.err)
			if got != tc.want {
				t.Fatalf("relayFailureText = %q, want %q", got, tc.want)
			}
		})
	}
}
