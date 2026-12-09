package main

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/forgeport"
)

type unconnectedCredentials struct{}

func (unconnectedCredentials) Token(context.Context, contracts.ForgeHost) (contracts.ForgeToken, error) {
	return contracts.ForgeToken{}, contracts.ErrForgeNotConnected
}

func (unconnectedCredentials) Invalidate(context.Context, contracts.ForgeHost) {}

func TestCompiledGitHubForgeOffersItsPullRequestEventFeed(t *testing.T) {
	forgeHost, err := contracts.ParseForgeHost(forgeport.GitHubHost)
	if err != nil {
		t.Fatal(err)
	}
	forge, err := forgeport.Open(context.Background(), forgeport.KindGitHub, forgeHost, unconnectedCredentials{})
	if err != nil {
		t.Fatalf("the GitHub forge compiled into the binary did not open: %v", err)
	}
	if _, ok := forge.(contracts.PullRequestFeed); !ok {
		t.Fatal("the GitHub forge compiled into the binary is not a pull request event feed, so the watch would only poll")
	}
}
