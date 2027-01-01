package state

import (
	"errors"
	"os"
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

func TestGatewayDefaultsAreReportedOnlyOnceChosen(t *testing.T) {
	st := newTestState(t)
	if got := st.DefaultGateways(); got.Chosen {
		t.Fatal("a fresh state reports chosen surfaces")
	}
	must(t, st.ChangeDefaultGateways(func(current GatewayDefaults) GatewayDefaults {
		current.Surfaces, current.Chosen = []string{}, true
		return current
	}))
	if got := st.DefaultGateways(); !got.Chosen || len(got.Surfaces) != 0 {
		t.Fatalf("saved app-only choice = %+v, want an empty chosen list", got)
	}
	must(t, st.ChangeDefaultGateways(func(current GatewayDefaults) GatewayDefaults {
		current.Surfaces, current.Chosen = []string{"chat", "pager"}, true
		return current
	}))
	if got := st.DefaultGateways(); !slices.Equal(got.Surfaces, []string{"chat", "pager"}) {
		t.Fatalf("saved = %v, want chat and pager", got.Surfaces)
	}
}

func TestAFailedSaveOfTheGatewayDefaultsChangesNeitherSetting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	failing := false
	st := NewStateWith(path, func(name string, data []byte, perm os.FileMode) error {
		if failing {
			return errors.New("disk full")
		}
		return os.WriteFile(name, data, perm)
	})
	must(t, st.ChangeDefaultGateways(func(current GatewayDefaults) GatewayDefaults {
		current.Surfaces, current.Chosen, current.Ask = []string{"chat"}, true, noticeroute.AskActive
		return current
	}))
	failing = true
	err := st.ChangeDefaultGateways(func(current GatewayDefaults) GatewayDefaults {
		current.Surfaces, current.Chosen, current.Ask = []string{"pager"}, true, noticeroute.AskApp
		return current
	})
	if err == nil {
		t.Fatal("a failed save was reported as done")
	}
	got := st.DefaultGateways()
	if !slices.Equal(got.Surfaces, []string{"chat"}) || got.Ask != noticeroute.AskActive {
		t.Fatalf("after the failed save got %+v, want the surfaces chat and the ask active", got)
	}
}
