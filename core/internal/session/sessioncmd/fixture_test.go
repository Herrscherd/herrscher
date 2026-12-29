package sessioncmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/vault"
	"github.com/Herrscherd/herrscher/internal/testsupport/vaultstate"
)

func TestMain(m *testing.M) {
	code, err := runSandboxed(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		code = 1
	}
	os.Exit(code)
}

func runSandboxed(m *testing.M) (int, error) {
	backendfixture.Declare(&plugin.Default)
	backendfixture.DeclareVendors(&plugin.Default)
	err := errors.Join(
		gitenvtest.PinGoCaches(),
		os.Setenv("HERRSCHER_BACKEND", "banyan"),
		os.Unsetenv("XDG_STATE_HOME"),
		os.Unsetenv("XDG_DATA_HOME"),
		os.Unsetenv("XDG_CACHE_HOME"),
	)
	if err != nil {
		return 1, err
	}
	restore, err := vaultstate.Isolate()
	if err != nil {
		return 1, err
	}
	code := gitenvtest.RunMain(m)
	return code, restore()
}

func TestTheSuiteNeverReachesTheRealHome(t *testing.T) {
	for what, find := range map[string]func() (string, error){
		"HOME":             os.UserHomeDir,
		"the config":       os.UserConfigDir,
		"the cache":        os.UserCacheDir,
		"the daemon state": func() (string, error) { return vault.DefaultDir(), nil },
	} {
		path, err := find()
		if err != nil {
			t.Fatal(err)
		}
		assertInSandbox(t, what, path)
	}
	if got := os.Getenv(vaultstate.KeyringVar); got != vaultstate.KeyringMocked {
		t.Fatalf("%s = %q, want the system keyring mocked", vaultstate.KeyringVar, got)
	}
}

func assertInSandbox(t *testing.T, what, path string) {
	t.Helper()
	rel, err := filepath.Rel(os.TempDir(), path)
	if path == "" || err != nil || !filepath.IsLocal(rel) {
		t.Fatalf("%s = %q, want a path inside the sandbox under %s", what, path, os.TempDir())
	}
}

type naming func(verb string) command.Name

func run(t *testing.T, declare func(messages *clitext.Messages, name func(verb string) command.Name) command.LeafNode, lang i18n.Language, args ...string) (string, error) {
	t.Helper()
	return dispatch(t.Context(), t, func(messages *clitext.Messages, name naming) []command.Command {
		return []command.Command{declare(messages, name)}
	}, lang, args...)
}

func dispatch(ctx context.Context, t *testing.T, declare func(messages *clitext.Messages, name naming) []command.Command, lang i18n.Language, args ...string) (string, error) {
	t.Helper()
	messages := clitext.NewMessages()
	var failures []error
	name := func(verb string) command.Name { return cli.TreeName(verb, &failures) }
	reg := cli.NewRegistry(messages)
	family := command.Family(name("session"), contracts.RoleOperator, declare(messages, name)...)
	if err := errors.Join(append(failures, reg.MountNative(family))...); err != nil {
		t.Fatal(err)
	}
	operator := authz.WithPrincipal(ctx, authz.Principal{ID: authz.LocalPrincipal})
	result, err := reg.Dispatch(operator, append([]string{"session"}, args...))
	return cli.Render(messages, result, err, slices.Contains(args, "--json"), lang)
}
