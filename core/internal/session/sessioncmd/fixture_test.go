package sessioncmd

import (
	"errors"
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestMain(m *testing.M) {
	os.Exit(gitenvtest.RunMain(m))
}

func run(t *testing.T, declare func(messages *clitext.Messages, name func(verb string) contracts.Name) contracts.LeafNode, lang i18n.Language, args ...string) (string, error) {
	t.Helper()
	messages := clitext.NewMessages()
	var failures []error
	name := func(verb string) contracts.Name { return cli.TreeName(verb, &failures) }
	reg := cli.NewRegistry(messages)
	family := contracts.Family(name("session"), contracts.RoleOperator, declare(messages, name))
	if err := errors.Join(append(failures, reg.MountNative(family))...); err != nil {
		t.Fatal(err)
	}
	ctx := authz.WithPrincipal(t.Context(), authz.Principal{ID: authz.LocalPrincipal})
	result, err := reg.Dispatch(ctx, append([]string{"session"}, args...))
	return cli.Render(messages, result, err, false, lang)
}
