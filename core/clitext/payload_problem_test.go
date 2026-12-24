package clitext

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/redact"
)

func TestPayloadProblemMapsAReadFailureToItsOwnKeyWithoutItsText(t *testing.T) {
	err := redact.JSONError(errors.New("the reader leaked TOKEN_SECRET"))
	key, params, ok := PayloadProblem(err)
	if !ok || key != HostErrPayloadRead || params != nil {
		t.Fatalf("PayloadProblem(read failure) = %q, %v, %v; want %q with no parameters", key, params, ok, HostErrPayloadRead)
	}
	if strings.Contains(err.Error(), "TOKEN_SECRET") {
		t.Fatalf("the redacted read failure quotes the reader: %v", err)
	}
}
