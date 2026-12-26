package accountview_test

import (
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accountview"
)

const vendor = "banyan"

func TestOnlyLocalSessionsWithoutAnAccountResumeUnderTheDefault(t *testing.T) {
	sessions := []state.Session{
		{Name: "a", Vendor: vendor, ResumeToken: "t"},
		{Name: "b", Vendor: vendor, Account: "perso", ResumeToken: "t"},
		{Name: "c", Vendor: vendor},
		{Name: "d", Vendor: "otherkind", ResumeToken: "t"},
		{Name: "e", Vendor: vendor, ResumeToken: "t", Host: "box"},
	}
	if got := accountview.ResumingUnderDefault(sessions, vendor); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("ResumingUnderDefault = %v, want [a]", got)
	}
}

func TestProfileUsersCountsSessionsFollowingTheDefault(t *testing.T) {
	sessions := []state.Session{
		{Name: "explicite", Vendor: vendor, Account: "perso"},
		{Name: "defaut", Vendor: vendor},
		{Name: "autre", Vendor: vendor, Account: "boulot"},
		{Name: "autre-vendeur", Vendor: "otherkind"},
		{Name: "explicite-distante", Vendor: vendor, Account: "perso", Host: "box"},
		{Name: "defaut-distante", Vendor: vendor, Host: "box"},
	}
	cases := map[string]struct {
		profile   string
		isDefault bool
		want      []string
	}{
		"a profile chosen by name":              {profile: "perso", want: []string{"explicite"}},
		"the default, chosen or followed":       {profile: "perso", isDefault: true, want: []string{"explicite", "defaut"}},
		"another profile that is not a default": {profile: "boulot", want: []string{"autre"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := accountview.ProfileUsers(sessions, vendor, tc.profile, tc.isDefault); !slices.Equal(got, tc.want) {
				t.Fatalf("users of %s = %v, want %v", tc.profile, got, tc.want)
			}
		})
	}
}
