package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestMentionsAreReadWithTheRightsOfTheirAuthor(t *testing.T) {
	operator := authz.WithPrincipal(t.Context(), authz.Principal{ID: authz.LocalPrincipal})
	cases := []struct {
		name    string
		author  string
		gateway string
		want    string
		unknown bool
	}{
		{name: "gateway that names nobody", gateway: "chat", unknown: true},
		{name: "operator writing for a gateway", author: authz.LocalPersonID, gateway: "chat", want: authz.LocalPrincipal},
		{name: "operator without a gateway", author: authz.LocalPersonID, want: authz.LocalPrincipal},
		{name: "person of a gateway", author: "42", gateway: "chat", want: "chat:42"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inbound := gateway.Inbound{AuthorID: tc.author, Conversation: contracts.Conversation{Gateway: tc.gateway}}
			reader, known := asAuthor(operator, inbound)
			if known == tc.unknown {
				t.Fatalf("author known = %v, want %v", known, !tc.unknown)
			}
			if got := authz.PrincipalFrom(reader).ID; known && got != tc.want {
				t.Fatalf("principal = %q, want %q", got, tc.want)
			}
		})
	}
}
