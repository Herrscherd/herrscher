package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
)

func TestProvisionFailureSpeaksTheAgentsWords(t *testing.T) {
	cause := errors.Join(errors.New("first"), &mcp.MissingEnvError{Server: "docs", Key: "TOKEN"})
	err := provisionFailure(cause)
	missing, ok := errors.AsType[*agent.MissingMCPEnvError](err)
	if !ok || missing.Server != "docs" || missing.Key != "TOKEN" {
		t.Fatalf("provision failure = %#v, want the missing TOKEN of docs", err)
	}
	if err.Error() != cause.Error() || !errors.Is(err, cause) {
		t.Fatalf("provision failure = %q, want the cause %q kept", err, cause)
	}
}
