package state

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
)

func TestNoticePolicyOfAFreshStateAsksEverywhereAndCutsNothing(t *testing.T) {
	policy := newTestState(t).NoticePolicy()
	if policy.Ask != noticeroute.AskEverywhere {
		t.Fatalf("ask = %q, want everywhere", policy.Ask)
	}
	if !policy.AdmitsEvent(noticeroute.Approval, "chat") {
		t.Fatal("a fresh state cuts an event on a surface")
	}
}

func TestChangedNoticePolicySurvivesAReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := LoadState(path)
	must(t, err)
	_, err = st.ChangeNoticePolicy(func(current noticeroute.Policy) noticeroute.Policy {
		return current.With(noticeroute.Turn, "chat", false).
			With(noticeroute.Approval, "pager", true)
	})
	must(t, err)
	_, err = st.ChangeNoticePolicy(func(current noticeroute.Policy) noticeroute.Policy {
		current.Ask = noticeroute.AskActive
		return current
	})
	must(t, err)
	reloaded, err := LoadState(path)
	must(t, err)
	policy := reloaded.NoticePolicy()
	if policy.Ask != noticeroute.AskActive {
		t.Fatalf("ask after reload = %q, want active", policy.Ask)
	}
	if policy.AdmitsEvent(noticeroute.Turn, "chat") {
		t.Fatal("the cut on turn for chat did not survive the reload")
	}
}

func TestSavedDefaultSurfacesAreReportedOnlyOnceChosen(t *testing.T) {
	st := newTestState(t)
	if _, saved := st.DefaultGatewaySurfaces(); saved {
		t.Fatal("a fresh state reports a saved default")
	}
	must(t, st.SaveDefaultGatewaySurfaces([]string{}))
	chosen, saved := st.DefaultGatewaySurfaces()
	if !saved || len(chosen) != 0 {
		t.Fatalf("saved app-only choice = %v (saved %v), want an empty saved choice", chosen, saved)
	}
	must(t, st.SaveDefaultGatewaySurfaces([]string{"chat", "pager"}))
	chosen, _ = st.DefaultGatewaySurfaces()
	if !slices.Equal(chosen, []string{"chat", "pager"}) {
		t.Fatalf("saved = %v, want chat and mail", chosen)
	}
}
