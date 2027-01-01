package gitcmd

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/reviewview"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
)

const testLimit = time.Minute

var errNoSuchSession = errors.New("no such session")

type recorded map[string]sessiongit.Session

func (r recorded) Session(name string) (sessiongit.Session, bool) {
	session, ok := r[name]
	return session, ok
}

func alpha(session sessiongit.Session) recorded {
	session.Name = "alpha"
	return recorded{session.Name: session}
}

func registry(t *testing.T, st recorded) *cli.Registry {
	t.Helper()
	declared, err := SessionCommands(Needs{
		Messages:       clitext.NewMessages(),
		Language:       func() i18n.Language { return i18n.English },
		Sessions:       st,
		UnknownSession: func(string) error { return errNoSuchSession },
		Review:         func(context.Context, sessiongit.Session) reviewview.Local { return reviewview.Local{} },
		CommitLimit:    testLimit,
		PushLimit:      testLimit,
	})
	if err != nil {
		t.Fatal(err)
	}
	var failures []error
	family := command.Family(cli.TreeName("session", &failures), contracts.RoleOperator, declared...).Stewards(command.SessionAll)
	if len(failures) > 0 {
		t.Fatal(errors.Join(failures...))
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := reg.MountNative(family); err != nil {
		t.Fatal(err)
	}
	return reg
}

func dispatched(t *testing.T, st recorded, args ...string) (string, error) {
	t.Helper()
	reg := registry(t, st)
	argv := append([]string{"session"}, args...)
	res, err := reg.Dispatch(t.Context(), argv)
	if err != nil {
		return "", err
	}
	out, err := cli.Render(clitext.NewMessages(), res, nil, reg.WantsJSON(argv), i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	return out, nil
}

func dispatchedView[V any](t *testing.T, st recorded, args ...string) (V, error) {
	t.Helper()
	var view V
	out, err := dispatched(t, st, append(args, "--json")...)
	if err != nil {
		return view, err
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	return view, nil
}

func english(t *testing.T, key clitext.Key) string {
	t.Helper()
	params := clitext.Params{clitext.ParamName: "alpha"}
	if key == clitext.SessionCommitTooLong {
		params[clitext.ParamLimit] = strconv.Itoa(sessiongit.CommitMessageLimit)
	}
	text, err := clitext.NewMessages().Text(i18n.English, key, params)
	if err != nil {
		t.Fatal(err)
	}
	return text
}
