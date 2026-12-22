package host

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestApproveDefaultsPersistsBoundedValues(t *testing.T) {
	reg, st := approveReg(t, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	argv := []string{"approve", "defaults", "--wait", "10m", "--mode", "accept-edits", "--session-cost", "12.5"}
	if _, err := reg.Dispatch(context.Background(), argv); err != nil {
		t.Fatalf("%v: %v", argv, err)
	}
	got := st.ExecutionDefaults()
	want := state.ExecutionDefaults{ApprovalWait: 10 * time.Minute, Mode: "accept-edits", SessionCost: 12.5, Subagents: true, Subscriptions: true}
	if got != want {
		t.Fatalf("defaults = %+v, want %+v", got, want)
	}
}

func TestApproveDefaultsWriteSurvivesAReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	reg, _ := approveRegOn(t, path, i18n.English, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	if _, err := reg.Dispatch(context.Background(), []string{"approve", "defaults", "--wait", "10m", "--mode", "accept-edits", "--session-cost", "12.5"}); err != nil {
		t.Fatalf("approve defaults: %v", err)
	}
	reloaded, err := state.LoadState(path)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	want := state.ExecutionDefaults{ApprovalWait: 10 * time.Minute, Mode: "accept-edits", SessionCost: 12.5, Subagents: true, Subscriptions: true}
	if got := reloaded.ExecutionDefaults(); got != want {
		t.Fatalf("after a reload the defaults are %+v, want %+v", got, want)
	}
}

func TestApproveDefaultsJSONAnswersTheEffectiveDefaults(t *testing.T) {
	reg, _ := approveReg(t, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	if _, err := cli.Plain(reg.Dispatch(context.Background(), []string{"approve", "defaults", "--session-cost", "12.5", "--day-cost", "40"})); err != nil {
		t.Fatalf("approve defaults --session-cost --day-cost: %v", err)
	}
	out, err := cli.Plain(reg.Dispatch(context.Background(), []string{"approve", "defaults", "--json"}))
	if err != nil {
		t.Fatalf("approve defaults --json: %v", err)
	}
	want := `{"wait":"5m0s","mode":"ask","session_cost":12.5,"day_cost":40,"subagents":true,"subscriptions":true,"learned_skills":"default","wait_min":"1m0s","wait_max":"13m30s","session_cost_max":1000,"day_cost_max":10000}`
	if out != want {
		t.Fatalf("answered %q, want %q", out, want)
	}
}

func TestApproveDefaultsRefusesOutOfBoundsValuesInEachLanguage(t *testing.T) {
	cases := []struct {
		lang i18n.Language
		word string
	}{
		{i18n.English, "invalid"},
		{i18n.French, "invalide"},
	}
	for _, c := range cases {
		reg, st := approveRegIn(t, c.lang, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
		refused := [][]string{
			{"approve", "defaults", "--wait", "2s"},
			{"approve", "defaults", "--wait", "90h"},
			{"approve", "defaults", "--wait", "soon"},
			{"approve", "defaults", "--session-cost", "-1"},
			{"approve", "defaults", "--session-cost", "NaN"},
			{"approve", "defaults", "--session-cost", "5000"},
		}
		for _, argv := range refused {
			_, err := reg.Dispatch(context.Background(), argv)
			if err == nil {
				t.Fatalf("%v must be refused", argv)
			}
			if !strings.Contains(err.Error(), c.word) {
				t.Fatalf("%v refused with %q, want the %v text containing %q", argv, err, c.lang, c.word)
			}
		}
		if got := st.ExecutionDefaults(); got != (state.ExecutionDefaults{ApprovalWait: state.DefaultApprovalWait, Subagents: true, Subscriptions: true}) {
			t.Fatalf("a refused write changed the defaults: %+v", got)
		}
	}
}

func TestApproveDefaultsAcceptsTheCeilingAndRefusesOneSecondMore(t *testing.T) {
	reg, st := approveReg(t, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	ceiling := approvalWaitCeiling()
	if _, err := reg.Dispatch(context.Background(), []string{"approve", "defaults", "--wait", ceiling.String()}); err != nil {
		t.Fatalf("the ceiling %v must be accepted: %v", ceiling, err)
	}
	if got := st.ExecutionDefaults().ApprovalWait; got != ceiling {
		t.Fatalf("wait = %v, want the ceiling %v", got, ceiling)
	}
	over := (ceiling + time.Second).String()
	if _, err := reg.Dispatch(context.Background(), []string{"approve", "defaults", "--wait", over}); err == nil {
		t.Fatalf("%v is above the ceiling and must be refused", over)
	}
}

func TestApproveDefaultsIsRefusedToASession(t *testing.T) {
	reg, st := approveReg(t, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	ctx := withSessionPrincipal(context.Background(), "s1")
	if _, err := reg.Dispatch(ctx, []string{"approve", "defaults", "--session-cost", "3"}); err == nil {
		t.Fatal("a session must not change the daemon defaults")
	}
	if got := st.ExecutionDefaults().SessionCost; got != 0 {
		t.Fatalf("session cost = %v, want the default 0", got)
	}
}

func TestApproveDefaultsRefusesAnUnknownModeWithoutChangingIt(t *testing.T) {
	reg, st := approveReg(t, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	if _, err := reg.Dispatch(context.Background(), []string{"approve", "defaults", "--mode", "loose"}); err == nil {
		t.Fatal("an unknown mode must be refused")
	}
	if got := st.ExecutionDefaults().Mode; got != "" {
		t.Fatalf("mode = %q after a refused write, want none", got)
	}
}

func TestApproveDefaultsWarnsWhenSmartHasNoBackend(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	reg, _ := approveReg(t, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	out, err := cli.Plain(reg.Dispatch(context.Background(), []string{"approve", "defaults", "--mode", "smart"}))
	if err != nil {
		t.Fatalf("approve defaults --mode smart: %v", err)
	}
	if !strings.Contains(out, "decides like ask") {
		t.Fatalf("answered %q, want the smart without backend warning", out)
	}
}

func TestApproveDefaultsLogsEveryChange(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	reg, _ := approveReg(t, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	if _, err := reg.Dispatch(context.Background(), []string{"approve", "defaults", "--mode", "accept-edits"}); err != nil {
		t.Fatalf("approve defaults: %v", err)
	}
	if !strings.Contains(logged.String(), "approval defaults changed") || !strings.Contains(logged.String(), "accept-edits") {
		t.Fatalf("the change left no trace in the daemon log: %q", logged.String())
	}
}

func TestApproveDefaultsLogsNothingForAnIdenticalChange(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	reg, _ := approveReg(t, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	if _, err := reg.Dispatch(context.Background(), []string{"approve", "defaults", "--mode", "accept-edits"}); err != nil {
		t.Fatalf("approve defaults: %v", err)
	}
	logged.Reset()
	if _, err := reg.Dispatch(context.Background(), []string{"approve", "defaults", "--mode", "accept-edits"}); err != nil {
		t.Fatalf("approve defaults again: %v", err)
	}
	if logged.Len() != 0 {
		t.Fatalf("an identical change must not be logged, got %q", logged.String())
	}
}

func TestTheApprovalWaitCeilingIsTheCommonBoundOfTheHostPaths(t *testing.T) {
	if got := approvalWaitCeiling(); got != min(bridgeDeskBound(), hookDeskBound()) {
		t.Fatalf("ceiling = %v, want the minimum of the bridge %v and hook %v desk bounds", got, bridgeDeskBound(), hookDeskBound())
	}
	if got := approvalWaitCeiling(); got != state.MaxApprovalWait {
		t.Fatalf("ceiling = %v, want state.MaxApprovalWait %v", got, state.MaxApprovalWait)
	}
	if got := BridgeApprovalWait(); got != 14*time.Minute {
		t.Fatalf("bridge approval wait = %v, want 14m0s", got)
	}
	if got := HookAnswerWait(); got != 14*time.Minute+30*time.Second {
		t.Fatalf("hook answer wait = %v, want 14m30s", got)
	}
	if BridgeApprovalWait() >= agent.HookWait {
		t.Fatalf("the bridge waits %v, which reaches the hook's %v cut", BridgeApprovalWait(), agent.HookWait)
	}
	if HookAnswerWait() >= agent.HookWait {
		t.Fatalf("the hook answer waits %v, which reaches the hook's %v cut", HookAnswerWait(), agent.HookWait)
	}
	if bridgeDeskBound() >= BridgeApprovalWait() || hookDeskBound() >= HookAnswerWait() {
		t.Fatalf("a desk bound must stay below its answer wait: bridge %v of %v, hook %v of %v", bridgeDeskBound(), BridgeApprovalWait(), hookDeskBound(), HookAnswerWait())
	}
}

func TestApproveDefaultsSetsTheDaemonLearnedSkillsDefault(t *testing.T) {
	reg, st := approveReg(t, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	if _, err := cli.Plain(reg.Dispatch(context.Background(), []string{"approve", "defaults", "--learned-skills", "on"})); err != nil {
		t.Fatalf("approve defaults --learned-skills on: %v", err)
	}
	if got := st.ExecutionDefaults().LearnedSkills; got != state.LearnedSkillsOn {
		t.Fatalf("learned skills = %q, want %q", got, state.LearnedSkillsOn)
	}
	if _, err := cli.Plain(reg.Dispatch(context.Background(), []string{"approve", "defaults", "--learned-skills", "default"})); err != nil {
		t.Fatalf("approve defaults --learned-skills default: %v", err)
	}
	if got := st.ExecutionDefaults().LearnedSkills; got != "" {
		t.Fatalf("learned skills = %q after default, want the plugin default", got)
	}
}

func TestApproveDefaultsRefusesAnUnknownLearnedSkillsValueWithoutChangingIt(t *testing.T) {
	reg, st := approveReg(t, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	if _, err := cli.Plain(reg.Dispatch(context.Background(), []string{"approve", "defaults", "--learned-skills", "on"})); err != nil {
		t.Fatalf("approve defaults --learned-skills on: %v", err)
	}
	if _, err := cli.Plain(reg.Dispatch(context.Background(), []string{"approve", "defaults", "--learned-skills", "maybe"})); err == nil {
		t.Fatal("approve defaults --learned-skills maybe was accepted")
	}
	if got := st.ExecutionDefaults().LearnedSkills; got != state.LearnedSkillsOn {
		t.Fatalf("learned skills = %q after a refused value, want %q", got, state.LearnedSkillsOn)
	}
}
