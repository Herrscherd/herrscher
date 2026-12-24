package forgecmd_test

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
)

func TestPRVerbsAskTheGateForTheEffectTheyNeed(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		recorded bool
		effect   contracts.Effect
	}{
		{name: "status", args: []string{"status", "--name", "alpha"}, recorded: true, effect: contracts.EffectRead},
		{name: "show", args: []string{"show", "--name", "alpha"}, recorded: true, effect: contracts.EffectRead},
		{name: "checks", args: []string{"checks", "--name", "alpha"}, recorded: true, effect: contracts.EffectRead},
		{name: "comments", args: []string{"comments", "--name", "alpha"}, recorded: true, effect: contracts.EffectRead},
		{name: "reply", args: []string{"reply", "--name", "alpha", "--thread", "t", "--body", "b"}, recorded: true, effect: contracts.EffectWrite},
		{name: "ready", args: []string{"ready", "--name", "alpha"}, recorded: true, effect: contracts.EffectWrite},
		{name: "resolve", args: []string{"resolve", "--name", "alpha", "--thread", "t"}, recorded: true, effect: contracts.EffectWrite},
		{name: "comment-line", args: []string{"comment-line", "--name", "alpha", "--path", "a.go", "--line", "3", "--body", "b"}, recorded: true, effect: contracts.EffectWrite},
		{name: "open", args: []string{"open", "--name", "alpha", "--title", "T"}, effect: contracts.EffectSend},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
			if tc.recorded {
				if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen, HeadSHA: verdictRecordedHead}); err != nil {
					t.Fatal(err)
				}
			}
			gate := &recordingGate{}
			opened := 0
			reg := newPRRegistryWithGate(t, st, gate, countingOpener(&forgefake.Fake{Pull: forgefake.OpenPull(t)}, &opened))
			if _, err := runPR(t, reg, tc.args...); err != nil {
				t.Logf("%s after the gate: %v", tc.name, err)
			}
			requireSingleGateCall(t, gate.calls, tc.effect)
		})
	}
}

func TestIssueVerbsAskTheGateForTheEffectTheyNeed(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		effect contracts.Effect
	}{
		{name: "list", args: []string{"list", "--name", "alpha"}, effect: contracts.EffectRead},
		{name: "show", args: []string{"show", "--name", "alpha", "--number", "7"}, effect: contracts.EffectRead},
		{name: "open", args: []string{"open", "--name", "alpha", "--title", "T"}, effect: contracts.EffectSend},
		{name: "comment", args: []string{"comment", "--name", "alpha", "--number", "7", "--body", "b"}, effect: contracts.EffectSend},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := sessionforgetest.State(t, sessionforgetest.Clone(t), "")
			gate := &recordingGate{}
			opened := 0
			reg := newPRRegistryWithGate(t, st, gate, countingOpener(&forgefake.Fake{Pull: forgefake.OpenPull(t)}, &opened))
			if _, err := reg.Dispatch(t.Context(), append([]string{"session", "issue"}, tc.args...)); err != nil {
				t.Logf("%s after the gate: %v", tc.name, err)
			}
			requireSingleGateCall(t, gate.calls, tc.effect)
		})
	}
}
