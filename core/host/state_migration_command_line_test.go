package host

import "testing"

func TestCommandLineQuotesOnlyTheWordsAShellWouldSplit(t *testing.T) {
	for _, tc := range []struct {
		name string
		want string
	}{
		{"revue", "herrscher session gateways revue forum"},
		{"ops room", "herrscher session gateways 'ops room' forum"},
		{"a'b", `herrscher session gateways 'a'\''b' forum`},
	} {
		if got := commandLine([]string{"herrscher", "session", "gateways", tc.name, "forum"}); got != tc.want {
			t.Errorf("commandLine(%q) = %s, want %s", tc.name, got, tc.want)
		}
	}
}
