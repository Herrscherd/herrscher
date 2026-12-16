package approval

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestToolAccessOfGivesEveryModeAKnownLevel(t *testing.T) {
	for _, mode := range Modes() {
		if level := ToolAccessOf(mode.String()); level == 0 {
			t.Errorf("mode %s maps to no tool access level", mode)
		}
	}
}

func TestToolAccessOfNamesTheLevelEachModeGives(t *testing.T) {
	cases := []struct {
		word string
		want contracts.ToolAccess
	}{
		{word: "plan", want: contracts.ToolAccessReadOnly},
		{word: "ask", want: contracts.ToolAccessAsk},
		{word: "smart", want: contracts.ToolAccessAsk},
		{word: "accept-edits", want: contracts.ToolAccessAcceptEdits},
		{word: "strict", want: contracts.ToolAccessAllowlist},
		{word: "auto", want: contracts.ToolAccessUnrestricted},
		{word: "bypass", want: contracts.ToolAccessUnrestricted},
		{word: "", want: 0},
		{word: "read-only", want: 0},
	}
	for _, tc := range cases {
		if got := ToolAccessOf(tc.word); got != tc.want {
			t.Errorf("ToolAccessOf(%q) = %v, want %v", tc.word, got, tc.want)
		}
	}
}
