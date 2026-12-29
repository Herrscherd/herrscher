package movecmd

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
)

const thisMachine = "here"

var errDisk = errors.New("the disk is read only")

type askedMover struct {
	receipt  relocation.Receipt
	forecast relocation.Forecast
	err      error
	asked    []relocation.Request
	checked  []relocation.Request
}

func (m *askedMover) Check(_ context.Context, request relocation.Request) relocation.Forecast {
	m.checked = append(m.checked, request)
	return m.forecast
}

func (m *askedMover) Move(_ context.Context, request relocation.Request) (relocation.Receipt, error) {
	m.asked = append(m.asked, request)
	return m.receipt, m.err
}

func dispatch(t *testing.T, mover Mover, lang i18n.Language, principal authz.Principal, args ...string) (string, error) {
	t.Helper()
	return dispatchAs(t, mover, lang, principal, false, args...)
}

func dispatchAs(t *testing.T, mover Mover, lang i18n.Language, principal authz.Principal, asJSON bool, args ...string) (string, error) {
	t.Helper()
	messages := clitext.NewMessages()
	var failures []error
	name := func(verb string) command.Name { return cli.TreeName(verb, &failures) }
	leaf := Leaf(name, Needs{
		Messages:  messages,
		Mover:     mover,
		Language:  func(string) i18n.Language { return lang },
		LocalHost: thisMachine,
		Explain: func(lang i18n.Language, refusal error) error {
			text, _ := messages.ErrorText(lang, refusal)
			return cli.Phrase(text, refusal)
		},
	})
	reg := cli.NewRegistry(messages)
	family := command.Family(name("session"), contracts.RoleOperator, leaf)
	if err := errors.Join(append(failures, reg.MountNative(family))...); err != nil {
		t.Fatal(err)
	}
	argv := append([]string{"session", "move"}, args...)
	result, err := reg.Dispatch(authz.WithPrincipal(t.Context(), principal), argv)
	return cli.Render(messages, result, err, asJSON, lang)
}

func local() authz.Principal {
	return authz.Principal{ID: authz.LocalPrincipal}
}

func TestTheCommandAsksForTheMoveItReads(t *testing.T) {
	for _, tc := range []struct {
		name      string
		principal authz.Principal
		args      []string
		want      relocation.Request
	}{
		{"to another host", local(), []string{"--name", " alpha ", "--host", " spare "}, relocation.Request{Session: "alpha", Host: "spare"}},
		{"to this machine", local(), []string{"--name", "alpha", "--host", thisMachine}, relocation.Request{Session: "alpha"}},
		{"after the turn", local(), []string{"--name", "alpha", "--host", "spare", "--wait"}, relocation.Request{Session: "alpha", Host: "spare", Wait: true}},
		{"from its own turn", authz.Principal{ID: authz.LocalPrincipal, Session: "alpha"}, []string{"--name", "alpha", "--host", "spare"}, relocation.Request{Session: "alpha", Host: "spare", Caller: "alpha"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mover := &askedMover{}
			if _, err := dispatch(t, mover, i18n.English, tc.principal, tc.args...); err != nil {
				t.Fatalf("move: %v", err)
			}
			if len(mover.asked) != 1 || mover.asked[0] != tc.want {
				t.Fatalf("asked = %+v, want one %+v", mover.asked, tc.want)
			}
		})
	}
}

func TestTheCommandNeedsASessionAndAHost(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want error
	}{
		{"no session", []string{"--name", " ", "--host", "spare"}, errNoName},
		{"no host", []string{"--name", "alpha", "--host", " "}, errNoHost},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mover := &askedMover{}
			if _, err := dispatch(t, mover, i18n.English, local(), tc.args...); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if len(mover.asked) != 0 {
				t.Fatalf("asked = %+v, an unreadable command moves nothing", mover.asked)
			}
		})
	}
}

func TestTheCommandTellsHowTheMoveWent(t *testing.T) {
	for _, tc := range []struct {
		name    string
		lang    i18n.Language
		receipt relocation.Receipt
		want    string
	}{
		{"resumed", i18n.English, relocation.Receipt{Resumed: true}, "session alpha moved to spare"},
		{"without its conversation", i18n.English, relocation.Receipt{}, "session alpha moved to spare without resume: the conversation does not follow"},
		{"postponed", i18n.French, relocation.Receipt{Postponed: true}, "la session alpha migrera vers spare à la fin de ce tour"},
		{
			"with a copy left behind", i18n.French,
			relocation.Receipt{Resumed: true, OriginLeft: errDisk},
			"session alpha déplacée sur spare\nl'ancien worktree de alpha reste sur son hôte d'origine : the disk is read only",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := dispatch(t, &askedMover{receipt: tc.receipt}, tc.lang, local(), "--name", "alpha", "--host", "spare")
			if err != nil {
				t.Fatalf("move: %v", err)
			}
			if got != tc.want {
				t.Fatalf("reply = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTheRefusalOfTheMoverIsKept(t *testing.T) {
	_, err := dispatch(t, &askedMover{err: relocation.ErrBusy}, i18n.English, local(), "--name", "alpha", "--host", "spare")
	if !errors.Is(err, relocation.ErrBusy) {
		t.Fatalf("err = %v, want ErrBusy", err)
	}
}
