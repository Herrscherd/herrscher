package manager

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestProjectErrorsReachTheCLILocalizedWithTheirNoticeCode(t *testing.T) {
	cases := []struct {
		err  error
		code contracts.Code
	}{
		{&ProjectNotFoundError{Name: "shop"}, contracts.CodeProjectNotFound},
		{&ProjectExistsError{Name: "shop"}, contracts.CodeProjectExists},
		{&ProjectNoRepoError{Name: "shop"}, contracts.CodeProjectNoRepo},
		{&RepoNotInProjectError{Repo: "web", Project: "shop"}, contracts.CodeRepoNotInProject},
		{&RepoAmbiguousError{Project: "shop", Repos: []string{"api", "web"}}, contracts.CodeRepoAmbiguous},
		{&RepoNotFoundError{Name: "ghost"}, contracts.CodeRepoNotFound},
	}
	for _, tc := range cases {
		noticed, ok := errors.AsType[contracts.NoticeError](tc.err)
		if !ok {
			t.Fatalf("%T carries no notice", tc.err)
		}
		notice := noticed.Notice()
		if notice.Code != tc.code {
			t.Fatalf("%T notice code = %v, want %v", tc.err, notice.Code, tc.code)
		}
		want, err := contracts.NewRenderer().Render(i18n.French, notice)
		if err != nil {
			t.Fatalf("%T: render French: %v", tc.err, err)
		}
		got := cli.Localize(clitext.NewMessages(), tc.err, i18n.French).Error()
		if got != want {
			t.Fatalf("%T localized = %q, want the French notice %q", tc.err, got, want)
		}
		if got == tc.err.Error() {
			t.Fatalf("%T still rendered in English: %q", tc.err, got)
		}
	}
}
