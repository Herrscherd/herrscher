package agent

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestAnUnsupportedServerIsNamedInTheOperatorsLanguage(t *testing.T) {
	err := &contracts.UnsupportedServerError{Backend: "Cedar", Server: "docs", Transport: "http"}
	key, params, ok := MaterializeProblem(err, "")
	if !ok || key != clitext.HostErrMCPTransport || params[clitext.ParamServer] != "docs" || params[clitext.ParamProvider] != "Cedar" {
		t.Fatalf("MaterializeProblem = %q, %v, %v", key, params, ok)
	}
}
