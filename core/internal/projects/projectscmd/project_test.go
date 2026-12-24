package projectscmd_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestEachChangeAnswersTheProjectAsItStandsInJSON(t *testing.T) {
	opened := newDesk(t)
	opened.checkedOut["api"] = true
	steps := []struct {
		want string
		argv []string
	}{
		{`[]`, []string{"list"}},
		{`{"name":"shop","abbrev":"SP","repos":[]}`, []string{"create", "--name", shop}},
		{`{"name":"shop","abbrev":"SP","repos":["api"]}`, []string{"repo-add", "--project", shop, "--repo", "api"}},
		{`{"name":"shop","abbrev":"KM","repos":["api"]}`, []string{"abbrev-set", "--project", shop, "--abbrev", "km"}},
		{`{"name":"shop","abbrev":"KM","repos":["api"]}`, []string{"show", "--name", shop}},
		{`[{"name":"shop","abbrev":"KM","repos":["api"]}]`, []string{"list"}},
		{`{"name":"shop","abbrev":"KM","repos":[]}`, []string{"repo-remove", "--project", shop, "--repo", "api"}},
		{`{"name":"shop","abbrev":"SP","repos":[]}`, []string{"abbrev-clear", "--project", shop}},
	}
	for _, step := range steps {
		argv := append([]string{"project"}, step.argv...)
		if got := opened.must(t, owner, append(argv, "--json")...); strings.TrimSpace(got) != step.want {
			t.Fatalf("%v = %s, want %s", argv, got, step.want)
		}
	}
	if opened.saves != 5 {
		t.Fatalf("the daemon waited for %d writes, want the 5 changes and no read", opened.saves)
	}
}

func TestAProjectIsCreatedOnceUnderAValidName(t *testing.T) {
	opened := newDesk(t)
	opened.must(t, owner, "project", "create", "--name", shop)
	_, err := opened.as(t, owner, "project", "create", "--name", shop)
	if exists, found := errors.AsType[*projects.ExistsError](err); !found || exists.Name != shop {
		t.Fatalf("second create = %v, want an ExistsError naming %s", err, shop)
	}
	_, err = opened.as(t, owner, "project", "create", "--name", "bad/name")
	if _, refused := errors.AsType[*cli.InvalidValueError](err); !refused {
		t.Fatalf("invalid name = %v, want an InvalidValueError", err)
	}
}

func TestARepositoryIsAddedOnceWhenItsDirectoryExists(t *testing.T) {
	opened := openShop(t)
	opened.checkedOut["api"] = true
	_, err := opened.as(t, owner, "project", "repo-add", "--project", shop, "--repo", "missing")
	if missing, found := errors.AsType[*projects.RepoNotFoundError](err); !found || missing.Name != "missing" {
		t.Fatalf("a repository without directory = %v, want a RepoNotFoundError", err)
	}
	opened.must(t, owner, "project", "repo-add", "--project", shop, "--repo", "api")
	opened.refused(t, owner, projects.ErrRepoListed, "project", "repo-add", "--project", shop, "--repo", "api")
	if got := opened.project(t).Repos; !slices.Equal(got, []string{"api"}) {
		t.Fatalf("repos = %v, want api once", got)
	}
	opened.refused(t, owner, projects.ErrRepoNotInProject, "project", "repo-remove", "--project", shop, "--repo", "web")
}

func TestAnUnknownProjectIsNamed(t *testing.T) {
	opened := newDesk(t)
	for _, argv := range [][]string{
		{"project", "show", "--name", "ghost"},
		{"project", "repo-add", "--project", "ghost", "--repo", "api"},
		{"project", "repo-remove", "--project", "ghost", "--repo", "api"},
		{"project", "abbrev-clear", "--project", "ghost"},
	} {
		_, err := opened.as(t, owner, argv...)
		if unknown, found := errors.AsType[*projects.NotFoundError](err); !found || unknown.Name != "ghost" {
			t.Fatalf("%v = %v, want a NotFoundError naming ghost", argv, err)
		}
	}
}

func TestAMalformedAbbreviationIsRefused(t *testing.T) {
	opened := openShop(t)
	for _, bad := range []string{"", "NBX1", "TOOLONG", "N B", "N-", "É", "1"} {
		_, err := opened.as(t, owner, "project", "abbrev-set", "--project", shop, "--abbrev="+bad)
		if _, refused := errors.AsType[*cli.InvalidValueError](err); !refused {
			t.Fatalf("abbreviation %q = %v, want an InvalidValueError", bad, err)
		}
	}
}

func TestAReadOnlyMemberChangesNothing(t *testing.T) {
	opened := governedShop(t, "api")
	opened.checkedOut["web"] = true
	opened.must(t, admin, "project", "abbrev-set", "--project", shop, "--abbrev", "SH")
	before := opened.project(t)
	for _, argv := range [][]string{
		{"abbrev-set", "--abbrev", "XX"},
		{"abbrev-clear"},
		{"repo-add", "--repo", "web"},
		{"repo-remove", "--repo", "api"},
		{"add", "--member", "max", "--role", "read"},
		{"role", "--member", "lea", "--role", "admin"},
		{"remove", "--member", "sam"},
		{"invite", "--role", "write"},
		{"visibility", "--visibility", "private"},
		{"element", "--kind", "repo", "--ref", "api", "--visibility", "private"},
	} {
		opened.refused(t, reader, projects.ErrRole, append(append([]string{"project"}, argv...), "--project", shop)...)
	}
	after := opened.project(t)
	if after.Abbrev != before.Abbrev || !slices.Equal(after.Repos, before.Repos) || len(after.Members) != len(before.Members) {
		t.Fatalf("the refused changes left %+v, want %+v", after, before)
	}
}

func TestAnUnregisteredHostIsRefused(t *testing.T) {
	governedShop(t).refused(t, admin, projects.ErrHostUnregistered, "project", "host-add", "--project", shop, "--host", "nowhere")
}

func TestAPrivateProjectIsUnknownToItsReadOnlyMembers(t *testing.T) {
	opened := governedShop(t, "api")
	opened.must(t, admin, "project", "visibility", "--project", shop, "--visibility", "private")
	if text := opened.must(t, reader, "project", "list"); strings.Contains(text, shop) {
		t.Fatalf("lea lists %q, the private project must not appear", text)
	}
	if text := opened.must(t, admin, "project", "list"); !strings.Contains(text, shop) {
		t.Fatalf("the admin lists %q, the project must appear", text)
	}
	opened.refused(t, reader, projects.ErrUnknown, "project", "show", "--name", shop)
}

func TestAnAgentListsOnlyTheProjectsItsPersonSees(t *testing.T) {
	opened := governedShop(t, "api")
	opened.must(t, owner, "project", "create", "--name", "vault")
	opened.must(t, owner, "project", "add", "--project", "vault", "--member", "sam", "--role", "admin")
	opened.must(t, admin, "project", "visibility", "--project", "vault", "--visibility", "private")
	if err := opened.store.AddSessionInSlot(state.Session{Person: "lea", Name: "alpha", Scratch: true}, nil); err != nil {
		t.Fatal(err)
	}
	got := opened.must(t, authz.SessionPrincipal("alpha").ID, "project", "list", "--json")
	if want := `[{"name":"shop","abbrev":"SP","repos":["api"]}]`; strings.TrimSpace(got) != want {
		t.Fatalf("an agent of lea lists %s, want only the project lea is a member of", got)
	}
}

func TestAPrivateRepositoryIsHiddenFromAReadOnlyMember(t *testing.T) {
	opened := governedShop(t, "api", "web")
	opened.must(t, admin, "project", "element", "--project", shop, "--kind", "repo", "--ref", "web", "--visibility", "private")
	for _, argv := range [][]string{{"project", "show", "--name", shop}, {"project", "show", "--name", shop, "--json"}} {
		if seen := opened.must(t, reader, argv...); strings.Contains(seen, "web") || !strings.Contains(seen, "api") {
			t.Fatalf("%v shows %q to a read-only member, want api only", argv, seen)
		}
		if seen := opened.must(t, admin, argv...); !strings.Contains(seen, "web") {
			t.Fatalf("%v shows %q to the admin, want web too", argv, seen)
		}
	}
}

func TestAPublicElementAnswersTheTokenOfItsLink(t *testing.T) {
	opened := governedShop(t, "api")
	if err := opened.store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "lead", Project: shop, Repo: "api"}, nil); err != nil {
		t.Fatal(err)
	}
	text := opened.must(t, admin, "project", "element", "--project", shop, "--kind", "session", "--ref", "lead", "--visibility", "public")
	if !strings.Contains(text, "lnk_") {
		t.Fatalf("reply %q carries no link token", text)
	}
	if got := opened.store.ProjectElementVisibility(shop, projects.ElementSession, "lead"); got != projects.VisibilityPublic {
		t.Fatalf("recorded visibility = %q, want public", got)
	}

	var view struct {
		Kind       string `json:"kind"`
		Ref        string `json:"ref"`
		Visibility string `json:"visibility"`
		Token      string `json:"token"`
	}
	body := opened.must(t, admin, "project", "element", "--project", shop, "--kind", "repo", "--ref", "api", "--visibility", "public", "--json")
	if err := json.Unmarshal([]byte(body), &view); err != nil {
		t.Fatal(err)
	}
	if view.Kind != "repo" || view.Ref != "api" || view.Visibility != "public" || !strings.HasPrefix(view.Token, "lnk_") {
		t.Fatalf("the element is %+v, want it with its link token", view)
	}
}

func TestAnElementTheProjectDoesNotHoldIsRefused(t *testing.T) {
	opened := governedShop(t, "api")
	for kind, want := range map[string]error{"repo": projects.ErrRepoNotInProject, "session": projects.ErrElementUnknown} {
		opened.refused(t, admin, want, "project", "element", "--project", shop, "--kind", kind, "--ref", "ghost", "--visibility", "public")
	}
}

func TestAnUnknownElementKindOrVisibilityIsRefused(t *testing.T) {
	opened := governedShop(t, "api")
	for _, words := range [][2]string{{"pipeline", "project"}, {"repo", "everyone"}} {
		_, err := opened.as(t, admin, "project", "element", "--project", shop, "--kind", words[0], "--ref", "api", "--visibility", words[1])
		if _, refused := errors.AsType[*cli.InvalidValueError](err); !refused {
			t.Fatalf("%v = %v, want an InvalidValueError", words, err)
		}
	}
}

func TestAHintIsWrittenInTheLanguageOfTheOperator(t *testing.T) {
	opened := openShop(t)
	opened.lang = i18n.French
	french := clitext.NewMessages().For(i18n.French)
	roles := clitext.Params{clitext.ParamAllowed: clitext.JoinWords(projects.Roles(), ", ")}
	for _, tt := range []struct {
		want string
		argv []string
	}{
		{french.Text(clitext.ProjectHintName, nil), []string{"create", "--name", "bad/name"}},
		{french.Text(clitext.ProjectHintRepoName, nil), []string{"repo-add", "--project", shop, "--repo", "bad/name"}},
		{french.Text(clitext.ProjectHintRole, roles), []string{"invite", "--project", shop, "--role", "chief"}},
		{french.Text(clitext.ProjectHintMember, nil), []string{"remove", "--project", shop, "--member", " "}},
		{french.Text(clitext.ProjectHintToken, nil), []string{"join"}},
	} {
		_, err := opened.as(t, owner, append([]string{"project"}, tt.argv...)...)
		requireHint(t, err, tt.want)
	}
}
