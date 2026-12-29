package compaction

import (
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"errors"
	"slices"
	"strconv"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func oakAt(percent int, stage *fakeStage) contracts.Plugin {
	return oakPlugin(triggeredStage{fakeStage: stage, percent: percent})
}

func leaving(tokens int) *fakeStage {
	return &fakeStage{result: contracts.CompactResult{TokensAfter: tokens, TokensMeasured: true}}
}

func TestAutomaticRunPicksTheStagesDueAtTheUsage(t *testing.T) {
	tests := []struct {
		host    int
		trigger int
		used    int
		want    []string
		full    bool
	}{
		{host: 80, trigger: 50, used: 90_000},
		{host: 80, trigger: 50, used: 100_000, want: []string{"oak"}},
		{host: 80, trigger: 50, used: 160_000, want: []string{"oak", "backend"}, full: true},
		{host: 80, trigger: 0, used: 100_000},
		{host: 80, trigger: 0, used: 160_000, want: []string{"oak", "backend"}, full: true},
		{host: 80, trigger: 90, used: 100_000},
		{host: 80, trigger: 90, used: 160_000, want: []string{"oak", "backend"}, full: true},
		{host: 80, trigger: 80, used: 100_000},
		{host: 80, trigger: 80, used: 160_000, want: []string{"oak", "backend"}, full: true},
		{host: 0, trigger: 50, used: 190_000},
	}
	for _, tc := range tests {
		t.Run(strconv.Itoa(tc.host)+" and "+strconv.Itoa(tc.trigger)+" at "+strconv.Itoa(tc.used), func(t *testing.T) {
			fixture := newRunnerFixture(t, settingsOf(tc.host, oakAt(tc.trigger, leaving(0))), &fakeBridge{})
			run := fixture.dueAt(tc.used, windowTokens)
			if run.full != tc.full || !slices.Equal(run.names, tc.want) {
				t.Fatalf("dueAt(%d) = %+v, want %v full %t", tc.used, run, tc.want, tc.full)
			}
		})
	}
}

func TestAStageWithoutATriggerWaitsForTheHostThreshold(t *testing.T) {
	stage := leaving(100_000)
	fixture := newRunnerFixture(t, settingsOf(80, oakPlugin(stage)), &fakeBridge{})
	fixture.turnEndsAt(t, 100_000)
	if len(stage.requests) != 0 {
		t.Fatalf("the stage ran %d times under the host threshold, want none", len(stage.requests))
	}
	fixture.turnEndsAt(t, 160_000)
	if len(stage.requests) != 1 || len(fixture.bridge.requests) != 1 {
		t.Fatalf("stage ran %d times and backend %d, want once each", len(stage.requests), len(fixture.bridge.requests))
	}
}

func TestAnEarlyStageRunsBeforeTheBackendAndNotAgain(t *testing.T) {
	stage := leaving(110_000)
	fixture := newRunnerFixture(t, settingsOf(80, oakAt(50, stage)), &fakeBridge{})
	fixture.turnEndsAt(t, 100_000)
	fixture.turnEndsAt(t, 105_000)
	if len(stage.requests) != 1 || len(fixture.bridge.requests) != 0 {
		t.Fatalf("stage ran %d times and backend %d, want the stage once while the usage stayed above its threshold", len(stage.requests), len(fixture.bridge.requests))
	}
	fixture.turnEndsAt(t, 170_000)
	if len(stage.requests) != 2 || len(fixture.bridge.requests) != 1 {
		t.Fatalf("stage ran %d times and backend %d, want the whole stack at the host threshold", len(stage.requests), len(fixture.bridge.requests))
	}
}

func TestAnEarlyStageRearmsWhenTheUsageFallsUnderItsThreshold(t *testing.T) {
	stage := leaving(110_000)
	fixture := newRunnerFixture(t, settingsOf(80, oakAt(50, stage)), &fakeBridge{})
	fixture.turnEndsAt(t, 100_000)
	fixture.turnEndsAt(t, 110_000)
	fixture.turnEndsAt(t, 90_000)
	if len(stage.requests) != 1 {
		t.Fatalf("stage ran %d times, want once before the usage climbs again", len(stage.requests))
	}
	stage.result.TokensAfter = 60_000
	fixture.turnEndsAt(t, 100_000)
	if len(stage.requests) != 2 {
		t.Fatalf("stage ran %d times once the usage climbed back, want 2", len(stage.requests))
	}
}

func TestAnEarlyStageThatLeavesTooMuchChainsTheRestOfTheStack(t *testing.T) {
	stage := leaving(170_000)
	fixture := newRunnerFixture(t, settingsOf(80, oakAt(50, stage)), &fakeBridge{})
	fixture.turnEndsAt(t, 100_000)
	if len(stage.requests) != 1 || len(fixture.bridge.requests) != 1 {
		t.Fatalf("stage ran %d times and backend %d, want once each in the same turn", len(stage.requests), len(fixture.bridge.requests))
	}
}

func TestAnEarlyStageAloneInTheStackChainsNoEmptyPass(t *testing.T) {
	stage := leaving(170_000)
	settings := settingsOf(80, oakAt(50, stage))
	settings.Stack = []string{"oak"}
	fixture := newRunnerFixture(t, settings, &fakeBridge{})
	fixture.turnEndsAt(t, 100_000)
	if len(stage.requests) != 1 {
		t.Fatalf("stage ran %d times, want once", len(stage.requests))
	}
	if started := fixture.voice.of(contracts.EventCompactionStarted); len(started) != 1 {
		t.Fatalf("started events = %+v, want only the early pass", started)
	}
	if len(fixture.voice.failures) != 0 {
		t.Fatalf("failures = %+v, want none", fixture.voice.failures)
	}
}

func TestACompactionThatFreesTooLittleSaysSoOnceAndRearms(t *testing.T) {
	fixture := newRunnerFixture(t, settingsOf(50), answering(measured(150_000), measured(10_000)))
	fixture.turnEndsAt(t, 150_000)
	fixture.turnEndsAt(t, 150_000)
	if len(fixture.bridge.requests) != 1 {
		t.Fatalf("compactions = %d, want one while the context stays above the threshold", len(fixture.bridge.requests))
	}
	status := fixture.voice.of(contracts.EventStatus)
	if len(status) != 1 || eventview.Of(status[0]).Text == "" {
		t.Fatalf("status events = %+v, want one with its text", status)
	}
	fixture.turnEndsAt(t, 10_000)
	fixture.turnEndsAt(t, 150_000)
	if len(fixture.bridge.requests) != 2 {
		t.Fatalf("compactions = %d once the context climbed back, want 2", len(fixture.bridge.requests))
	}
}

func TestACompactionThatMeasuresNothingDoesNotLoopAndRearms(t *testing.T) {
	fixture := newRunnerFixture(t, settingsOf(50), answering(unmeasured()))
	fixture.turnEndsAt(t, 150_000)
	fixture.turnEndsAt(t, 150_000)
	if len(fixture.bridge.requests) != 1 {
		t.Fatalf("compactions = %d, want one while the context stays above the threshold", len(fixture.bridge.requests))
	}
	fixture.turnEndsAt(t, 10_000)
	fixture.turnEndsAt(t, 150_000)
	if len(fixture.bridge.requests) != 2 {
		t.Fatalf("compactions = %d once the context climbed back, want 2", len(fixture.bridge.requests))
	}
}

func TestAFailedAutomaticCompactionIsNotRetriedAtTheNextTurn(t *testing.T) {
	fixture := newRunnerFixture(t, settingsOf(50), failing(errors.New("boom")))
	fixture.turnEndsAt(t, 150_000)
	fixture.turnEndsAt(t, 150_000)
	if len(fixture.bridge.requests) != 1 || len(fixture.voice.failures) != 1 {
		t.Fatalf("compactions = %d, failures = %d, want one of each", len(fixture.bridge.requests), len(fixture.voice.failures))
	}
}

func TestNothingIsCompactedWithoutAThresholdOrAReading(t *testing.T) {
	tests := []struct {
		name    string
		percent int
		reading int
	}{
		{name: "no threshold", percent: 0, reading: 190_000},
		{name: "no reading", percent: 50, reading: 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newRunnerFixture(t, settingsOf(tc.percent), &fakeBridge{})
			fixture.turnEndsAt(t, tc.reading)
			if len(fixture.bridge.requests) != 0 {
				t.Fatalf("compactions = %d, want none", len(fixture.bridge.requests))
			}
		})
	}
}

func TestTheThresholdOfTheSessionIsReadAtEachTurn(t *testing.T) {
	fixture := newRunnerFixture(t, settingsOf(90), &fakeBridge{})
	fixture.turnEndsAt(t, 150_000)
	if len(fixture.bridge.requests) != 0 {
		t.Fatalf("compactions = %d under the threshold, want none", len(fixture.bridge.requests))
	}
	fixture.percent = 50
	fixture.turnEndsAt(t, 150_000)
	if len(fixture.bridge.requests) != 1 {
		t.Fatalf("compactions = %d once the threshold went down, want one", len(fixture.bridge.requests))
	}
}
