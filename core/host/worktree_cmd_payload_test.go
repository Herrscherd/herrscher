package host

import (
	"context"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
)

func TestProvisionWorktreeMCPLocalizesAPayloadErrorWithoutEchoingIt(t *testing.T) {
	cases := []struct {
		name    string
		payload string
		markers []string
	}{
		{"syntax", `[{"name":"s","env":{"TOKEN":"abc"}}Q]`, []string{"Q", "TOKEN", "abc"}},
		{"type", `[{"name":98765432}]`, []string{"98765432"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := provisionWorktreeMCP(context.Background(), clitext.NewMessages(), config.ClientLanguage(), "/worktree", strings.NewReader(tc.payload))
			if err == nil {
				t.Fatal("a payload that does not decode was accepted")
			}
			for _, marker := range tc.markers {
				if strings.Contains(err.Error(), marker) {
					t.Fatalf("the verb's error quotes %q from the payload: %v", marker, err)
				}
			}
			if strings.Contains(err.Error(), "invalid JSON payload") {
				t.Fatalf("the verb's error is the developer text, not the catalog message: %v", err)
			}
		})
	}
}
