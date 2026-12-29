package handovercmd

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/handover"
)

const limit = 7 * time.Minute

func TestMain(m *testing.M) {
	os.Exit(gitenvtest.RunMain(m))
}

type askedDesk struct {
	done handover.Handover
	err  error

	asked     []handover.Order
	remaining time.Duration
}

func (d *askedDesk) HandOver(ctx context.Context, order handover.Order) (handover.Handover, error) {
	d.asked = append(d.asked, order)
	if deadline, bounded := ctx.Deadline(); bounded {
		d.remaining = time.Until(deadline)
	}
	return d.done, d.err
}

func handoff(t *testing.T, desk Desk, lang i18n.Language, caller string, args ...string) (string, error) {
	t.Helper()
	return dispatch(t, desk, lang, caller, append([]string{"session", "handoff"}, args...))
}

func dispatch(t *testing.T, desk Desk, lang i18n.Language, caller string, argv []string) (string, error) {
	t.Helper()
	messages := clitext.NewMessages()
	var failures []error
	name := func(verb string) command.Name { return cli.TreeName(verb, &failures) }
	leaf := Leaf(name, Needs{
		Messages: messages,
		Desk:     desk,
		Language: func(string) i18n.Language { return lang },
		Limit:    limit,
	})
	reg := cli.NewRegistry(messages)
	family := command.Family(name("session"), contracts.RoleOperator, leaf)
	if err := errors.Join(append(failures, reg.MountNative(family))...); err != nil {
		t.Fatal(err)
	}
	principal := authz.Principal{ID: authz.LocalPrincipal, Session: caller}
	result, err := reg.Dispatch(authz.WithPrincipal(t.Context(), principal), argv)
	return cli.Render(messages, result, err, false, lang)
}
