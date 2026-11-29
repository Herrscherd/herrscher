package host

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func (h *ciHarness) checksOf(ctx context.Context, forge contracts.Forge, pull contracts.PullRequest) contracts.ChecksState {
	state, _ := h.loop.prChecks(ctx, "alpha", forge, pull)
	return state
}

type requiredTestForge struct {
	*ciTestForge

	required    []contracts.RequiredCheck
	requiredErr error
}

func (f *requiredTestForge) RequiredChecks(context.Context, contracts.ForgeRepoRef, contracts.BranchName) ([]contracts.RequiredCheck, error) {
	return f.required, f.requiredErr
}

type endlessChecksForge struct {
	requiredTestForge
}

func (f *endlessChecksForge) Checks(context.Context, contracts.ForgeRepoRef, contracts.CommitSHA, contracts.PageRequest) (contracts.Page[contracts.Check], error) {
	return contracts.Page[contracts.Check]{Items: []contracts.Check{passingCheck("unit")}, Next: "more"}, nil
}

func passingCheck(name string) contracts.Check {
	return contracts.Check{Name: name, Status: contracts.CheckCompleted, Conclusion: contracts.ConclusionSuccess}
}

func pendingCheck(name string) contracts.Check {
	return contracts.Check{Name: name, Status: contracts.CheckInProgress}
}

func failingCheck(name string) contracts.Check {
	return contracts.Check{Name: name, Status: contracts.CheckCompleted, Conclusion: contracts.ConclusionFailure}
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
	h := newCIHarness(t)
	h.forge.checkPages = [][]contracts.Check{{failingCheck("unit")}}
	if got := h.checksOf(t.Context(), h.forge, h.pull("1", contracts.ChecksPassed)); got != contracts.ChecksFailed {
		t.Fatalf("state = %v, want failed from the listed checks, not the pull request summary", got)
	}
}

func TestAMissingForgeReadsNoChecks(t *testing.T) {
	h := newCIHarness(t)
	if got := h.checksOf(t.Context(), nil, h.pull("1", contracts.ChecksFailed)); got != contracts.ChecksUnknown {
		t.Fatalf("state = %v, want unknown without a forge", got)
	}
}

func TestNoRequirementReadsEveryCheck(t *testing.T) {
	cases := map[string]struct {
		pages [][]contracts.Check
		want  contracts.ChecksState
	}{
		"a failure": {[][]contracts.Check{{failingCheck("unit")}}, contracts.ChecksFailed},
		"a pass":    {[][]contracts.Check{{passingCheck("unit")}}, contracts.ChecksPassed},
		"no check":  {nil, contracts.ChecksNone},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			h := newCIHarness(t)
			h.forge.checkPages = tc.pages
			forge := &requiredTestForge{ciTestForge: h.forge}
			if got := h.checksOf(t.Context(), forge, h.pull("1", contracts.ChecksPending)); got != tc.want {
				t.Fatalf("state = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAnUnknownRequirementKeepsThePRPending(t *testing.T) {
	unknown := errors.Join(errors.New("ruleset read"), contracts.ErrRequiredChecksUnknown)
	cases := map[string][][]contracts.Check{
		"passing checks":  {{passingCheck("unit")}},
		"a failing check": {{failingCheck("unit")}},
	}
	for name, pages := range cases {
		t.Run(name, func(t *testing.T) {
			h := newCIHarness(t)
			h.forge.checkPages = pages
			forge := &requiredTestForge{ciTestForge: h.forge, required: []contracts.RequiredCheck{requiredUnit(t)}, requiredErr: unknown}
			if got := h.checksOf(t.Context(), forge, h.pull("1", contracts.ChecksPending)); got != contracts.ChecksPending {
				t.Fatalf("state = %v, want pending while the requirements are unknown", got)
			}
		})
	}
}

func TestAnUnreadableRequirementIsNeverGreen(t *testing.T) {
	h := newCIHarness(t)
	h.forge.checkPages = [][]contracts.Check{{passingCheck("unit")}}
	forge := &requiredTestForge{ciTestForge: h.forge, requiredErr: errors.New("forge refused the rules")}
	if got := h.checksOf(t.Context(), forge, h.pull("1", contracts.ChecksPending)); got != contracts.ChecksUnknown {
		t.Fatalf("state = %v, want unknown, never passed", got)
	}
}

func TestAnInvalidBaseBranchIsNeverGreen(t *testing.T) {
	h := newCIHarness(t)
	h.forge.checkPages = [][]contracts.Check{{passingCheck("unit")}}
	forge := &requiredTestForge{ciTestForge: h.forge, required: []contracts.RequiredCheck{requiredUnit(t)}}
	pull := h.pull("1", contracts.ChecksPending)
	pull.Base = ""
	if got := h.checksOf(t.Context(), forge, pull); got != contracts.ChecksUnknown {
		t.Fatalf("state = %v, want unknown for a base that names no branch", got)
	}
}

func TestARequiredCheckThatNoCheckReportsIsPending(t *testing.T) {
	h := newCIHarness(t)
	h.forge.checkPages = [][]contracts.Check{{passingCheck("lint")}}
	forge := &requiredTestForge{ciTestForge: h.forge, required: []contracts.RequiredCheck{requiredUnit(t)}}
	if got := h.checksOf(t.Context(), forge, h.pull("1", contracts.ChecksPending)); got != contracts.ChecksPending {
		t.Fatalf("state = %v, want pending while a required check is missing", got)
	}
}

func TestTheListingIsReadOnlyWhereItServes(t *testing.T) {
	cases := map[string]struct {
		forge func(h *ciHarness) contracts.Forge
		want  int
	}{
		"no interface": {func(h *ciHarness) contracts.Forge { return h.forge }, 1},
		"requirement readable": {func(h *ciHarness) contracts.Forge {
			return &requiredTestForge{ciTestForge: h.forge, required: []contracts.RequiredCheck{requiredUnit(t)}}
		}, 1},
		"requirement unknown": {func(h *ciHarness) contracts.Forge {
			return &requiredTestForge{ciTestForge: h.forge, requiredErr: contracts.ErrRequiredChecksUnknown}
		}, 0},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			h := newCIHarness(t)
			h.forge.checkPages = [][]contracts.Check{{passingCheck("unit")}}
			h.checksOf(t.Context(), tc.forge(h), h.pull("1", contracts.ChecksPending))
			if h.forge.checkCalls != tc.want {
				t.Fatalf("checks listed %d times, want %d", h.forge.checkCalls, tc.want)
			}
		})
	}
}

func TestAnIncompleteCheckListingIsNeverGreen(t *testing.T) {
	h := newCIHarness(t)
	forge := &endlessChecksForge{requiredTestForge{ciTestForge: h.forge, required: []contracts.RequiredCheck{requiredUnit(t)}}}
	if got := h.checksOf(t.Context(), forge, h.pull("1", contracts.ChecksPending)); got != contracts.ChecksUnknown {
		t.Fatalf("state = %v, want unknown when the listing is cut at the page limit", got)
	}
}
