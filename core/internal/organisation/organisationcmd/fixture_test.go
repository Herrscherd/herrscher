package organisationcmd_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/organisation/organisationcmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	acme       = "acme"
	admin      = authz.LocalPersonID
	member     = "ana"
	connection = "testbackend:max-1"
)

type endedLeases struct {
	ended []string
}

func (l *endedLeases) RevokePerson(connection, person string) int {
	l.ended = append(l.ended, connection+" "+person)
	return 1
}

type desk struct {
	reg    *cli.Registry
	store  *state.State
	leases *endedLeases
	acting string
	turns  []organisation.Turn
	period string
	now    time.Time
}

func newDesk(t *testing.T) *desk {
	t.Helper()
	store, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	opened := &desk{
		reg:    cli.NewRegistry(clitext.NewMessages()),
		store:  store,
		leases: &endedLeases{},
		acting: admin,
		now:    time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC),
	}
	err = organisationcmd.Mount(opened.reg, organisationcmd.Needs{
		Messages: clitext.NewMessages(),
		Language: func() i18n.Language { return i18n.English },
		People:   opened.store,
		Organisations: organisation.New(organisation.Needs{
			Store:  opened.store,
			Leases: opened.leases,
			Acting: func(context.Context) (string, error) { return opened.acting, nil },
			Leave: func(_ context.Context, org, person string) error {
				return opened.store.LeaveOrg(org, person, false)
			},
			Turns: func(period string) ([]organisation.Turn, error) {
				opened.period = period
				return opened.turns, nil
			},
			Now: func() time.Time { return opened.now },
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	return opened
}

func acmeDesk(t *testing.T) *desk {
	t.Helper()
	opened := newDesk(t)
	opened.must(t, admin, "org", "create", acme)
	opened.must(t, member, "org", "join", opened.invited(t))
	return opened
}

func (d *desk) as(t *testing.T, person string, argv ...string) (string, error) {
	t.Helper()
	d.acting = person
	result, err := d.reg.Dispatch(t.Context(), argv)
	if err != nil {
		return "", err
	}
	return cli.Render(clitext.NewMessages(), result, nil, d.reg.WantsJSON(argv), i18n.English)
}

func (d *desk) must(t *testing.T, person string, argv ...string) string {
	t.Helper()
	text, err := d.as(t, person, argv...)
	if err != nil {
		t.Fatalf("%v as %s: %v", argv, person, err)
	}
	return text
}

func (d *desk) invited(t *testing.T, more ...string) string {
	t.Helper()
	return tokenIn(t, d.must(t, admin, append([]string{"org", "invite", acme}, more...)...))
}

func (d *desk) ownsConnection(t *testing.T) {
	t.Helper()
	none := func() (map[string]bool, error) { return make(map[string]bool), nil }
	if err := d.store.AddDeclaredConnection(connection, "testbackend", admin, false, none); err != nil {
		t.Fatal(err)
	}
	if err := d.store.MoveConnectionToOrg(connection, acme); err != nil {
		t.Fatal(err)
	}
}

func tokenIn(t *testing.T, invited string) string {
	t.Helper()
	sample, err := organisation.NewInviteToken()
	if err != nil {
		t.Fatal(err)
	}
	for word := range strings.FieldsSeq(invited) {
		if len(word) == len(sample) {
			return word
		}
	}
	t.Fatalf("no token in the invitation %q", invited)
	return ""
}
