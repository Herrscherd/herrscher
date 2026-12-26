package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

func TestMentionTargetReadsAPlaceTheWayTheInterfaceWritesIt(t *testing.T) {
	known := []worktree.Project{
		{Name: "shop", Repositories: []string{"api", "site"}},
		{Name: "game", Repositories: []string{"engine"}},
	}
	cases := []struct {
		name  string
		own   string
		place string
		want  worktree.Target
		found bool
	}{
		{name: "own project", own: "game", want: worktree.Target{Project: "game"}, found: true},
		{name: "first repository of an own project that holds several", own: "shop", want: worktree.Target{Project: "shop", Repository: "api"}, found: true},
		{name: "own project not recorded", own: "tool", want: worktree.Target{Project: "tool"}, found: true},
		{name: "another project", own: "shop", place: "game", want: worktree.Target{Project: "game"}, found: true},
		{name: "repository of another project", own: "shop", place: "engine", want: worktree.Target{Project: "game"}, found: true},
		{name: "one repository among several", own: "game", place: "site", want: worktree.Target{Project: "shop", Repository: "site"}, found: true},
		{name: "project that holds several repositories", own: "game", place: "shop"},
		{name: "unknown place", own: "shop", place: "elsewhere"},
		{name: "session without a project"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, found := mentionTarget(known, tc.own, tc.place)
			if got != tc.want || found != tc.found {
				t.Fatalf("mentionTarget = %+v, %v, want %+v, %v", got, found, tc.want, tc.found)
			}
		})
	}
}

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
			inbound := contracts.Inbound{AuthorID: tc.author, Conversation: contracts.Conversation{Gateway: tc.gateway}}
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
