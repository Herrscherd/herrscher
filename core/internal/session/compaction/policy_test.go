package compaction

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/contextwindow"
)

func TestAPolicyWithoutSettingsRunsTheBackendAtTheDefaultThreshold(t *testing.T) {
	policy := policyOf(t, Settings{Messages: clitext.NewMessages(), Getenv: noEnv, Warn: (&warnings{}).add})
	if got := policy.PercentFor(nil); got != DefaultPercent {
		t.Fatalf("PercentFor(nil) = %d, want %d", got, DefaultPercent)
	}
	if got := policy.PercentFor(new(40)); got != 40 {
		t.Fatalf("PercentFor(40) = %d, want the choice of the session", got)
	}
	if got := policy.Stack(); !slices.Equal(got, []string{backend.CompactStageBackend}) {
		t.Fatalf("Stack() = %v, want the backend alone", got)
	}
}

func TestAPolicyRefusesSettingsThatMeanNothing(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Settings)
		want   error
	}{
		{name: "threshold", change: func(s *Settings) { s.Percent = new(101) }, want: backend.ErrAutoCompactPercentOutOfRange},
		{name: "same stage twice", change: func(s *Settings) { s.Stack = []string{"backend", "backend"} }},
		{name: "no plugin", change: func(s *Settings) { s.Stack = []string{"ghost"} }, want: ErrNoPlugin},
		{name: "no factory", change: func(s *Settings) {
			s.Stack = []string{"oak"}
			s.Compactors = []plugin.Plugin{{Manifest: contracts.Manifest{Kind: "oak"}}}
		}, want: ErrNoFactory},
		{name: "nothing built", change: func(s *Settings) {
			s.Stack = []string{"oak"}
			s.Compactors = []plugin.Plugin{oakPlugin(nil)}
		}, want: ErrNilCompactor},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			settings := settingsOf(80)
			tc.change(&settings)
			_, err := NewPolicy(t.Context(), settings)
			if err == nil || tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("NewPolicy = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestAStageTriggerOutOfRangeIsRefused(t *testing.T) {
	for _, percent := range []int{-1, 101} {
		t.Run(strconv.Itoa(percent), func(t *testing.T) {
			_, err := NewPolicy(t.Context(), settingsOf(80, oakAt(percent, leaving(0))))
			if !errors.Is(err, backend.ErrStageTriggerPercentOutOfRange) {
				t.Fatalf("NewPolicy = %v, want ErrStageTriggerPercentOutOfRange", err)
			}
			if !strings.Contains(err.Error(), "oak") || !strings.Contains(err.Error(), strconv.Itoa(percent)) {
				t.Fatalf("error = %q, want the stage and the value %d", err, percent)
			}
		})
	}
}

func TestAStageTriggerCountsOnlyUnderTheHostThreshold(t *testing.T) {
	for percent, want := range map[int]int{0: 80, 50: 50, 100: 80} {
		t.Run(strconv.Itoa(percent), func(t *testing.T) {
			policy := policyOf(t, settingsOf(80, oakAt(percent, leaving(0))))
			if got := policy.stageThreshold("oak", 80); got != want {
				t.Fatalf("stageThreshold = %d, want %d", got, want)
			}
		})
	}
}

func keyedStage(keys *[]string) plugin.Plugin {
	declared := oakPlugin(nil)
	declared.Manifest.Config = []contracts.Setting{{Key: "api_key", Env: "PRUNER_API_KEY", Required: true}}
	declared.Compactor = func(_ context.Context, cfg contracts.PluginConfig) (backend.Compactor, error) {
		*keys = append(*keys, cfg.Settings["api_key"])
		return leaving(0), nil
	}
	return declared
}

func TestAStageReceivesItsSettings(t *testing.T) {
	var keys []string
	settings := settingsOf(80, keyedStage(&keys))
	settings.Getenv = func(name string) string { return map[string]string{"PRUNER_API_KEY": "k-1"}[name] }
	policyOf(t, settings)
	if !slices.Equal(keys, []string{"k-1"}) {
		t.Fatalf("keys received = %v, want the one of the environment", keys)
	}
}

func TestAStageWithoutItsSettingsIsRefusedBeforeItIsBuilt(t *testing.T) {
	var keys []string
	_, err := NewPolicy(t.Context(), settingsOf(80, keyedStage(&keys)))
	refused, ok := errors.AsType[*SettingsError](err)
	if !ok || refused.Stage != "oak" {
		t.Fatalf("NewPolicy = %v, want a SettingsError of oak", err)
	}
	if _, ok := errors.AsType[*plugin.MissingSettingsError](err); !ok {
		t.Fatalf("NewPolicy = %v, want it to wrap the missing settings", err)
	}
	if !strings.Contains(err.Error(), "oak") || !strings.Contains(err.Error(), "PRUNER_API_KEY") {
		t.Fatalf("error = %q, want the stage and the variable", err)
	}
	if notice := refused.Notice(); notice.Code != contracts.CodeSettingMissing || !deliverable(notice) {
		t.Fatalf("notice = %+v, want a missing setting every language can show", notice)
	}
	if len(keys) != 0 {
		t.Fatalf("the stage was built with %v, want it left alone", keys)
	}
}

func TestAStageOutOfTheStackNeedsNoSetting(t *testing.T) {
	var keys []string
	settings := settingsOf(80)
	settings.Compactors = []plugin.Plugin{keyedStage(&keys)}
	policyOf(t, settings)
	if len(keys) != 0 {
		t.Fatalf("the stage was built with %v, want it left alone", keys)
	}
}

func TestTheContextLimitOfTheEnvironmentIsReadOrReported(t *testing.T) {
	tests := []struct {
		value string
		want  int
		warns int
	}{
		{value: "", want: 1000},
		{value: "12345", want: 12345},
		{value: "many", want: 1000, warns: 1},
	}
	for _, tc := range tests {
		t.Run(tc.value, func(t *testing.T) {
			var seen warnings
			settings := settingsOf(80)
			settings.ContextLimits = map[string]int{backendfixture.Kind: 1000}
			settings.Warn = seen.add
			settings.Getenv = func(name string) string {
				if name == contextwindow.EnvVar() {
					return tc.value
				}
				return ""
			}
			if got := policyOf(t, settings).LimitFor(backendfixture.Kind, windowTokens); got != tc.want {
				t.Fatalf("LimitFor = %d, want %d", got, tc.want)
			}
			if got := seen.of(clitext.WarnContextLimitEnv); len(got) != tc.warns {
				t.Fatalf("warnings = %+v, want %d", got, tc.warns)
			}
		})
	}
}

func TestAContextLimitForAnUnknownBackendIsReported(t *testing.T) {
	var seen warnings
	settings := settingsOf(80)
	settings.Warn = seen.add
	settings.ContextLimits = map[string]int{"ghost": 1, strings.ToUpper(backendfixture.Kind): 1}
	policyOf(t, settings)
	got := seen.of(clitext.WarnContextLimitUnknownVendor)
	if len(got) != 1 || got[0].params[clitext.ParamName] != "ghost" {
		t.Fatalf("warnings = %+v, want ghost alone", got)
	}
}

func TestTheContextLimitOfABackendMovesTheThreshold(t *testing.T) {
	settings := settingsOf(50)
	settings.ContextLimits = map[string]int{backendfixture.Kind: 400_000}
	fixture := newRunnerFixture(t, settings, &fakeBridge{})
	fixture.turnEndsAt(t, 150_000)
	if len(fixture.bridge.requests) != 0 {
		t.Fatalf("compactions = %d under the threshold of a larger context, want none", len(fixture.bridge.requests))
	}
	fixture.turnEndsAt(t, 200_000)
	if len(fixture.bridge.requests) != 1 {
		t.Fatalf("compactions = %d at the threshold, want one", len(fixture.bridge.requests))
	}
}
