package projectscmd_test

import (
	"context"
	"errors"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/projects/projectscmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	shop = "shop"

	owner    = authz.LocalPrincipal
	admin    = "chat:1"
	reader   = "chat:2"
	guest    = "chat:3"
	unlinked = "chat:9"
)

var inviteToken = regexp.MustCompile(`[0-9a-f]{64}`)

type desk struct {
	reg        *cli.Registry
	store      *state.State
	checkedOut map[string]bool
	lang       i18n.Language
	saves      int
	now        time.Time
}

func newDesk(t *testing.T) *desk {
	t.Helper()
	store, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	opened := &desk{
		reg:        cli.NewRegistry(clitext.NewMessages()),
		store:      store,
		checkedOut: make(map[string]bool),
		lang:       i18n.English,
		now:        time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC),
	}
	err = projectscmd.Mount(opened.reg, projectscmd.Needs{
		Messages: clitext.NewMessages(),
		Language: func() i18n.Language { return opened.lang },
		Projects: projects.New(projects.Needs{
			Store: opened.store,
			Acting: func(ctx context.Context) (authz.Actor, error) {
				return opened.store.ActorOfPrincipal(contracts.PrincipalFrom(ctx))
			},
			CheckedOut: func(repo string) bool { return opened.checkedOut[repo] },
			Save: func(write func() error) error {
				opened.saves++
				return write()
			},
			Now: func() time.Time { return opened.now },
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	return opened
}

func openShop(t *testing.T, repos ...string) *desk {
	t.Helper()
	opened := newDesk(t)
	if err := opened.store.AddProject(projects.Project{Name: shop, Repos: repos}); err != nil {
		t.Fatal(err)
	}
	for person, identity := range map[string]string{"sam": admin, "lea": reader, "max": guest} {
		if err := opened.store.AddPerson(organisation.Person{ID: person, Identities: []string{identity}}); err != nil {
			t.Fatal(err)
		}
	}
	return opened
}

func governedShop(t *testing.T, repos ...string) *desk {
	t.Helper()
	opened := openShop(t, repos...)
	sam := authz.PersonActor("sam")
	for _, member := range []projects.Member{{Member: "sam", Role: projects.RoleAdmin}, {Member: "lea", Role: projects.RoleRead}} {
		if err := opened.store.AddProjectMember(shop, member.Member, member.Role, sam, opened.now); err != nil {
			t.Fatal(err)
		}
	}
	return opened
}

func (d *desk) as(t *testing.T, principal string, argv ...string) (string, error) {
	t.Helper()
	result, err := d.reg.Dispatch(contracts.WithPrincipal(t.Context(), principal), argv)
	if err != nil {
		return "", err
	}
	return cli.Render(clitext.NewMessages(), result, nil, d.reg.WantsJSON(argv), d.lang)
}

func (d *desk) must(t *testing.T, principal string, argv ...string) string {
	t.Helper()
	text, err := d.as(t, principal, argv...)
	if err != nil {
		t.Fatalf("%v as %s: %v", argv, principal, err)
	}
	return text
}

func (d *desk) refused(t *testing.T, principal string, want error, argv ...string) {
	t.Helper()
	if _, err := d.as(t, principal, argv...); !errors.Is(err, want) {
		t.Fatalf("%v as %s = %v, want %v", argv, principal, err, want)
	}
}

func (d *desk) project(t *testing.T) projects.Project {
	t.Helper()
	project, found := d.store.FindProject(shop)
	if !found {
		t.Fatalf("no project %q", shop)
	}
	return project
}

func (d *desk) invited(t *testing.T, role string) string {
	t.Helper()
	text := d.must(t, admin, "project", "invite", "--project", shop, "--role", role)
	token := inviteToken.FindString(text)
	if token == "" {
		t.Fatalf("the invitation carries no token: %q", text)
	}
	return token
}

func requireHint(t *testing.T, err error, want string) {
	t.Helper()
	invalid, found := errors.AsType[*cli.InvalidValueError](err)
	if !found || invalid.Hint != want {
		t.Fatalf("err = %v, want the hint %q", err, want)
	}
}
