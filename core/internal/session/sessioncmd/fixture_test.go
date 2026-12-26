package sessioncmd

import (
	"context"
	"errors"
	"os"
	"slices"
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

type naming func(verb string) contracts.Name

func run(t *testing.T, declare func(messages *clitext.Messages, name func(verb string) contracts.Name) contracts.LeafNode, lang i18n.Language, args ...string) (string, error) {
	t.Helper()
	return dispatch(t.Context(), t, func(messages *clitext.Messages, name naming) []contracts.Command {
		return []contracts.Command{declare(messages, name)}
	}, lang, args...)
}

func dispatch(ctx context.Context, t *testing.T, declare func(messages *clitext.Messages, name naming) []contracts.Command, lang i18n.Language, args ...string) (string, error) {
	t.Helper()
	messages := clitext.NewMessages()
	var failures []error
	name := func(verb string) contracts.Name { return cli.TreeName(verb, &failures) }
	reg := cli.NewRegistry(messages)
	family := contracts.Family(name("session"), contracts.RoleOperator, declare(messages, name)...)
	if err := errors.Join(append(failures, reg.MountNative(family))...); err != nil {
		t.Fatal(err)
	}
	operator := authz.WithPrincipal(ctx, authz.Principal{ID: authz.LocalPrincipal})
	result, err := reg.Dispatch(operator, append([]string{"session"}, args...))
	return cli.Render(messages, result, err, slices.Contains(args, "--json"), lang)
}
