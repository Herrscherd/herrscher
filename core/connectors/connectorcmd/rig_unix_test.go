//go:build !windows

package connectorcmd

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func operatorContext(t *testing.T) context.Context {
	t.Helper()
	return authz.WithPrincipal(t.Context(), authz.Principal{ID: authz.LocalPrincipal})
}

func rendered(t *testing.T, result contracts.Result, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cli.Render(clitext.NewMessages(), result, nil, false, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
