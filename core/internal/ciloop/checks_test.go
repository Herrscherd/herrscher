package ciloop

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
)

func checksOf(t *testing.T, client contracts.Forge, pull contracts.PullRequest) contracts.ChecksState {
	t.Helper()
	state, _ := New(Needs{Limit: time.Minute}).checksState(t.Context(), exchange{session: "alpha", client: client, pull: pull})
	return state
}

type demandingForge struct {
	*forgefake.Fake

	required    []contracts.RequiredCheck
	requiredErr error
}

func (f *demandingForge) RequiredChecks(context.Context, contracts.ForgeRepoRef, contracts.BranchName) ([]contracts.RequiredCheck, error) {
	return f.required, f.requiredErr
}

type endlessChecksForge struct {
	demandingForge
}

func (f *endlessChecksForge) Checks(context.Context, contracts.ForgeRepoRef, contracts.CommitSHA, contracts.PageRequest) (contracts.Page[contracts.Check], error) {
	return contracts.Page[contracts.Check]{Items: []contracts.Check{forgefake.Passing("unit")}, Next: "more"}, nil
}

func requiredUnit(t *testing.T) contracts.RequiredCheck {
	t.Helper()
	required, err := contracts.NewRequiredCheck("unit", 0)
	if err != nil {
		t.Fatal(err)
	}
	return required
}

func TestAForgeWithoutRequiredChecksIsSummarizedFromItsChecks(t *testing.T) {
	client := &forgefake.Fake{}
	client.CheckPages = [][]contracts.Check{{forgefake.Failing("unit")}}
	if got := checksOf(t, client, forgefake.PullAt(t, "1", contracts.ChecksPassed)); got != contracts.ChecksFailed {
		t.Fatalf("state = %v, want failed from the listed checks, not the pull request summary", got)
	}
}

func TestAMissingForgeReadsNoChecks(t *testing.T) {
	if got := checksOf(t, nil, forgefake.PullAt(t, "1", contracts.ChecksFailed)); got != contracts.ChecksUnknown {
		t.Fatalf("state = %v, want unknown without a forge", got)
	}
}

func TestNoRequirementReadsEveryCheck(t *testing.T) {
	cases := map[string]struct {
		pages [][]contracts.Check
		want  contracts.ChecksState
	}{
		"a failure": {[][]contracts.Check{{forgefake.Failing("unit")}}, contracts.ChecksFailed},
		"a pass":    {[][]contracts.Check{{forgefake.Passing("unit")}}, contracts.ChecksPassed},
		"no check":  {nil, contracts.ChecksNone},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			client := &forgefake.Fake{}
			client.CheckPages = tc.pages
			demanding := &demandingForge{Fake: client}
			if got := checksOf(t, demanding, forgefake.PullAt(t, "1", contracts.ChecksPending)); got != tc.want {
				t.Fatalf("state = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAnUnknownRequirementKeepsThePRPending(t *testing.T) {
	unknown := errors.Join(errors.New("ruleset read"), contracts.ErrRequiredChecksUnknown)
	cases := map[string][][]contracts.Check{
		"passing checks":  {{forgefake.Passing("unit")}},
		"a failing check": {{forgefake.Failing("unit")}},
	}
	for name, pages := range cases {
		t.Run(name, func(t *testing.T) {
			client := &forgefake.Fake{}
			client.CheckPages = pages
			demanding := &demandingForge{Fake: client, required: []contracts.RequiredCheck{requiredUnit(t)}, requiredErr: unknown}
			if got := checksOf(t, demanding, forgefake.PullAt(t, "1", contracts.ChecksPending)); got != contracts.ChecksPending {
				t.Fatalf("state = %v, want pending while the requirements are unknown", got)
			}
		})
	}
}

func TestAnUnreadableRequirementIsNeverGreen(t *testing.T) {
	client := &forgefake.Fake{}
	client.CheckPages = [][]contracts.Check{{forgefake.Passing("unit")}}
	demanding := &demandingForge{Fake: client, requiredErr: errors.New("forge refused the rules")}
	if got := checksOf(t, demanding, forgefake.PullAt(t, "1", contracts.ChecksPending)); got != contracts.ChecksUnknown {
		t.Fatalf("state = %v, want unknown, never passed", got)
	}
}

func TestAnInvalidBaseBranchIsNeverGreen(t *testing.T) {
	client := &forgefake.Fake{}
	client.CheckPages = [][]contracts.Check{{forgefake.Passing("unit")}}
	demanding := &demandingForge{Fake: client, required: []contracts.RequiredCheck{requiredUnit(t)}}
	pull := forgefake.PullAt(t, "1", contracts.ChecksPending)
	pull.Base = ""
	if got := checksOf(t, demanding, pull); got != contracts.ChecksUnknown {
		t.Fatalf("state = %v, want unknown for a base that names no branch", got)
	}
}

func TestARequiredCheckThatNoCheckReportsIsPending(t *testing.T) {
	client := &forgefake.Fake{}
	client.CheckPages = [][]contracts.Check{{forgefake.Passing("lint")}}
	demanding := &demandingForge{Fake: client, required: []contracts.RequiredCheck{requiredUnit(t)}}
	if got := checksOf(t, demanding, forgefake.PullAt(t, "1", contracts.ChecksPending)); got != contracts.ChecksPending {
		t.Fatalf("state = %v, want pending while a required check is missing", got)
	}
}

func TestTheListingIsReadOnlyWhereItServes(t *testing.T) {
	cases := map[string]struct {
		client func(fake *forgefake.Fake) contracts.Forge
		want   int
	}{
		"no interface": {func(fake *forgefake.Fake) contracts.Forge { return fake }, 1},
		"requirement readable": {func(fake *forgefake.Fake) contracts.Forge {
			return &demandingForge{Fake: fake, required: []contracts.RequiredCheck{requiredUnit(t)}}
		}, 1},
		"requirement unknown": {func(fake *forgefake.Fake) contracts.Forge {
			return &demandingForge{Fake: fake, requiredErr: contracts.ErrRequiredChecksUnknown}
		}, 0},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			client := &forgefake.Fake{}
			client.CheckPages = [][]contracts.Check{{forgefake.Passing("unit")}}
			checksOf(t, tc.client(client), forgefake.PullAt(t, "1", contracts.ChecksPending))
			if client.CheckCalls != tc.want {
				t.Fatalf("checks listed %d times, want %d", client.CheckCalls, tc.want)
			}
		})
	}
}

func TestAnIncompleteCheckListingIsNeverGreen(t *testing.T) {
	client := &forgefake.Fake{}
	demanding := &endlessChecksForge{demandingForge{Fake: client, required: []contracts.RequiredCheck{requiredUnit(t)}}}
	if got := checksOf(t, demanding, forgefake.PullAt(t, "1", contracts.ChecksPending)); got != contracts.ChecksUnknown {
		t.Fatalf("state = %v, want unknown when the listing is cut at the page limit", got)
	}
}

func redOf(t *testing.T, client contracts.Forge, pull contracts.PullRequest) Red {
	t.Helper()
	found, err := findRedCheck(t.Context(), client, pull)
	if err != nil {
		t.Fatal(err)
	}
	return found.report()
}

func TestTheRedReportCountsEveryFailedCheckOfTheHead(t *testing.T) {
	client := &forgefake.Fake{CheckPages: [][]contracts.Check{{forgefake.Failing("unit"), forgefake.Passing("lint"), forgefake.Failing("e2e")}}}
	want := Red{Check: "unit", Failed: 2, Total: 3, Counted: true}
	if got := redOf(t, client, forgefake.PullAt(t, "1", contracts.ChecksFailed)); got != want {
		t.Fatalf("red = %+v, want %+v", got, want)
	}
}

func TestTheRedReportNamesTheFirstFailedCheck(t *testing.T) {
	client := &forgefake.Fake{CheckPages: [][]contracts.Check{{forgefake.Passing("lint"), forgefake.Failing("e2e"), forgefake.Failing("unit")}}}
	if got := redOf(t, client, forgefake.PullAt(t, "1", contracts.ChecksFailed)); got.Check != "e2e" {
		t.Fatalf("first failed check = %q, want e2e", got.Check)
	}
}

func TestAnIncompleteCheckListingIsNotCountedAsRed(t *testing.T) {
	client := &forgefake.Fake{}
	demanding := &endlessChecksForge{demandingForge{Fake: client, required: []contracts.RequiredCheck{requiredUnit(t)}}}
	if got := redOf(t, demanding, forgefake.PullAt(t, "1", contracts.ChecksPending)); got.Counted {
		t.Fatalf("red = %+v, want the counts left out of an incomplete listing", got)
	}
}
