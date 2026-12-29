package forgecmd_test

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/reviewloop"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/forgecmd"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const exchangeLimit = 10 * time.Second

var errUnknownSession = errors.New("no such session")

type forgeOpener = func(context.Context, contracts.ForgeHost, forge.Credentials) (forge.Forge, error)

func commandNeeds(needs sessionforge.Needs) forgecmd.Needs {
	return forgecmd.Needs{
		Messages:       needs.Messages,
		Desk:           sessionforge.NewDesk(needs),
		Language:       needs.Language,
		CallerLanguage: func() i18n.Language { return i18n.English },
		UnknownSession: func(string) error { return errUnknownSession },
		Listed:         func(context.Context, string) bool { return true },
		Close:          func(context.Context, string) error { return nil },
		Clone:          func(context.Context, string, string) (string, error) { return "", nil },
		Delegate:       refuseDelegation,
		Trust:          func() reviewloop.Trust { return reviewloop.NewTrust(nil) },
		Limit:          exchangeLimit,
		SpawnLimit:     exchangeLimit,
	}
}

func refuseDelegation(context.Context, gateway.DelegateRequest, func(string) error) (string, error) {
	return "", sessionforge.ErrNoCoordinator
}

func mounted(t *testing.T, needs forgecmd.Needs) *cli.Registry {
	t.Helper()
	leaves, err := forgecmd.SessionCommands(needs)
	if err != nil {
		t.Fatal(err)
	}
	var failures []error
	name := cli.TreeName("session", &failures)
	if len(failures) > 0 {
		t.Fatal(failures)
	}
	reg := cli.NewRegistry(needs.Messages)
	if err := reg.MountNative(command.Family(name, contracts.RoleOperator, leaves...)); err != nil {
		t.Fatal(err)
	}
	return reg
}

func deskRegistry(t *testing.T, needs sessionforge.Needs) *cli.Registry {
	t.Helper()
	sessionforgetest.RegisterForgeHost(t)
	return mounted(t, commandNeeds(needs))
}

func prRegistry(t *testing.T, st *state.State, client forge.Forge) *cli.Registry {
	t.Helper()
	return deskRegistry(t, sessionforgetest.Needs(st, client))
}

func prRegistryWithOpener(t *testing.T, st *state.State, opener forgeOpener) *cli.Registry {
	t.Helper()
	needs := sessionforgetest.Needs(st, nil)
	needs.Open = opener
	return deskRegistry(t, needs)
}

func operator(ctx context.Context) context.Context {
	return authz.WithPrincipal(ctx, authz.Principal{ID: authz.LocalPrincipal})
}

func dispatchText(ctx context.Context, reg *cli.Registry, argv []string) (string, error) {
	res, err := reg.Dispatch(ctx, argv)
	return cli.Render(clitext.NewMessages(), res, err, reg.WantsJSON(argv), i18n.English)
}

func renderResult(res contracts.Result, asJSON bool) (string, error) {
	return cli.Render(clitext.NewMessages(), res, nil, asJSON, i18n.English)
}

func runPR(t *testing.T, reg *cli.Registry, args ...string) (string, error) {
	t.Helper()
	return dispatchText(operator(t.Context()), reg, append([]string{"session", "pr"}, args...))
}

func runIssue(t *testing.T, reg *cli.Registry, args ...string) (string, error) {
	t.Helper()
	return dispatchText(operator(t.Context()), reg, append([]string{"session", "issue"}, args...))
}

func countingOpener(client forge.Forge, opened *int) forgeOpener {
	return func(context.Context, contracts.ForgeHost, forge.Credentials) (forge.Forge, error) {
		*opened++
		return client, nil
	}
}

type gateCall struct {
	repository string
	effect     contracts.Effect
}

type recordingGate struct {
	calls  []gateCall
	passed func(context.Context, forge.RepoRef, contracts.Effect) (forge.Credentials, error)
}

func (g *recordingGate) credentials(ctx context.Context, repository forge.RepoRef, effect contracts.Effect) (forge.Credentials, error) {
	g.calls = append(g.calls, gateCall{repository: repository.Namespace() + "/" + repository.Name(), effect: effect})
	return g.passed(ctx, repository, effect)
}

func newPRRegistryWithGate(t *testing.T, st *state.State, gate *recordingGate, opener forgeOpener) *cli.Registry {
	t.Helper()
	needs := sessionforgetest.Needs(st, nil)
	needs.Open = opener
	gate.passed = needs.Credentials
	needs.Credentials = gate.credentials
	return deskRegistry(t, needs)
}

func requireSingleGateCall(t *testing.T, calls []gateCall, effect contracts.Effect) {
	t.Helper()
	want := gateCall{repository: "acme/widget", effect: effect}
	if len(calls) == 0 {
		t.Fatalf("gate not asked, want %+v", want)
	}
	for _, call := range calls {
		if call != want {
			t.Fatalf("gate calls = %+v, want only %+v", calls, want)
		}
	}
}

func englishText(t *testing.T, key clitext.Key, params clitext.Params) string {
	t.Helper()
	text, err := clitext.NewMessages().Text(i18n.English, key, params)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func printable(value string) string {
	escaped, ok := clitext.Printable(clitext.Params{clitext.ParamValue: value})[clitext.ParamValue].(string)
	if !ok {
		return ""
	}
	return escaped
}
