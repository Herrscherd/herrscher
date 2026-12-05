package host

import (
	"context"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestProvisionWorktreeMCPDoesNotEchoThePayloadByte(t *testing.T) {
	payload := strings.NewReader(`[{"name":"s","env":{"TOKEN":"abc"}}Q]`)
	err := provisionWorktreeMCP(context.Background(), nil, clitext.ClientLanguage(), "/worktree", payload)
	if err == nil {
		t.Fatal("a payload that is not JSON was accepted")
	}
	if strings.Contains(err.Error(), "Q") {
		t.Fatalf("the verb's error quotes the payload byte that broke the parse: %v", err)
	}
}
