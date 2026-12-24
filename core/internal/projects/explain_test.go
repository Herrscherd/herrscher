package projects_test

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

var errDiskFull = errors.New("disk full")

func TestARefusalIsExplainedInTheLanguageOfTheReader(t *testing.T) {
	messages := clitext.NewMessages()
	shop := clitext.Params{clitext.ParamProject: "shop"}
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		says := messages.For(lang)
		for _, tt := range []struct {
			cause error
			want  string
		}{
			{projects.ErrNotMember, says.Text(clitext.ProjectNotMember, shop)},
			{projects.ErrLastOwner, says.Text(clitext.ProjectLastOwner, nil)},
			{projects.ErrMemberUnknown, says.Text(clitext.ProjectMemberUnknown, nil)},
			{projects.ErrMemberListed, says.Text(clitext.ProjectMemberListed, nil)},
			{projects.ErrHostUnregistered, says.Text(clitext.ProjectHostUnknown, nil)},
			{projects.ErrHostUnknown, says.Text(clitext.ProjectHostNotDeclared, shop)},
			{projects.ErrHostListed, says.Text(clitext.ProjectHostListed, nil)},
			{projects.ErrElementUnknown, says.Text(clitext.ProjectElementUnknown, nil)},
			{projects.ErrConnectionListed, says.Text(clitext.ProjectConnectionListed, nil)},
			{projects.ErrNotGoverned, says.Text(clitext.ProjectNotGoverned, nil)},
			{authz.ErrCallerUnlinked, says.Text(clitext.ProjectCallerUnlinked, nil)},
			{organisation.ErrInviteExpired, says.Text(clitext.ProjectInviteExpired, nil)},
			{organisation.ErrInviteUnknown, says.Text(clitext.ProjectInviteUnknown, nil)},
			{
				&projects.RepoListedError{Repo: "api", Project: "shop"},
				says.Text(clitext.ProjectRepoAlready, clitext.Params{clitext.ParamRepo: "api", clitext.ParamProject: "shop"}),
			},
			{
				&projects.RoleError{Required: projects.RoleWrite},
				says.Text(clitext.ProjectRoleTooLow, clitext.Params{clitext.ParamProject: "shop", clitext.ParamRole: says.Text(clitext.ProjectRoleLabelWrite, nil)}),
			},
		} {
			explained := projects.Explain(messages, lang, projects.Refused("shop", tt.cause))
			if !errors.Is(explained, tt.cause) {
				t.Errorf("%v explained as %v lost its cause", tt.cause, explained)
			}
			if got := cli.Localize(messages, explained, lang).Error(); got != tt.want {
				t.Errorf("%v explained as %q, want %q", tt.cause, got, tt.want)
			}
		}
	}
}

func TestARefusalNamingAProjectCarriesItsNotice(t *testing.T) {
	messages := clitext.NewMessages()
	for _, tt := range []struct {
		cause error
		code  contracts.Code
	}{
		{projects.ErrUnknown, contracts.CodeProjectNotFound},
		{projects.ErrExists, contracts.CodeProjectExists},
		{&projects.NoRepoError{Name: "shop"}, contracts.CodeProjectNoRepo},
		{&projects.RepoNotInProjectError{Repo: "web", Project: "shop"}, contracts.CodeRepoNotInProject},
		{&projects.RepoAmbiguousError{Project: "shop", Repos: []string{"api", "web"}}, contracts.CodeRepoAmbiguous},
		{&projects.RepoNotFoundError{Name: "ghost"}, contracts.CodeRepoNotFound},
	} {
		explained := projects.Explain(messages, i18n.French, projects.Refused("shop", tt.cause))
		noticed, found := errors.AsType[contracts.NoticeError](explained)
		if !found || noticed.Notice().Code != tt.code {
			t.Errorf("%v explained as %v, want the notice %v", tt.cause, explained, tt.code)
			continue
		}
		want, err := contracts.NewRenderer().Render(i18n.French, noticed.Notice())
		if err != nil {
			t.Fatal(err)
		}
		if got := cli.Localize(messages, explained, i18n.French).Error(); got != want || got == explained.Error() {
			t.Errorf("%v is said %q, want the French notice %q", tt.cause, got, want)
		}
	}
}

func TestAnUnforeseenRefusalKeepsItsCauseAsDetail(t *testing.T) {
	messages := clitext.NewMessages()
	explained := projects.Explain(messages, i18n.English, projects.Refused("shop", errDiskFull))
	if !errors.Is(explained, errDiskFull) {
		t.Fatalf("explained = %v, want the cause kept", explained)
	}
	if got := projects.Explain(messages, i18n.English, errDiskFull); !errors.Is(got, errDiskFull) || got.Error() != errDiskFull.Error() {
		t.Fatalf("an error that is no refusal became %v", got)
	}
}
