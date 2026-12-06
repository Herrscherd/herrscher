package main

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestRealCatalogsDeclareEachMessageOnce(t *testing.T) {
	if err := clitext.NewMessages().Err(); err != nil {
		t.Fatalf("the host and the plugins imported by plugins.go must declare each message once in every language: %v", err)
	}
}
