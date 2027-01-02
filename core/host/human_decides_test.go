package host

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval"
)

type unmountedTree struct{}

func (unmountedTree) HumanDecides([]string) (bool, bool) { return false, false }

func TestMountedVerbsNeedAPersonThroughTheTreeOnTheRealPath(t *testing.T) {
	reg := productionRegistry(t)
	approvals := testApprovals(t, underTree(reg))
	unanswered, cancel := context.WithCancel(t.Context())
	cancel()
	everyCall := approval.Policy{{Decision: approval.Allow, Tool: "Bash"}}
	cases := []struct {
		subject string
		human   bool
	}{
		{"herrscher config set approvals.pluginWrites allow", true},
		{"herrscher config set other value", false},
		{"herrscher config get approvals.pluginWrites", false},
		{"herrscher host set laptop --allow-all-projects", true},
		{"herrscher host set laptop --max-sessions 3", false},
		{"herrscher host add laptop --ssh u@h --workspace /w --host-key SHA256:abc", true},
		{"herrscher host add laptop --ssh u@h --workspace /w", false},
		{"herrscher host trust laptop", true},
		{"herrscher host list", false},
		{"herrscher person add alice", true},
		{"herrscher person link alice wireless:1", true},
		{"herrscher person list", false},
		{"herrscher vault set db", true},
		{"herrscher vault rm db", true},
		{"herrscher vault rotate db", true},
		{"herrscher vault export", true},
		{"herrscher vault list", false},
		{"herrscher role grant chat:1 owner", true},
		{"herrscher role revoke chat:1 owner", true},
		{"herrscher role list", false},
		{"herrscher role show chat:1", false},
		{"herrscher device pair", true},
		{"herrscher device approve ABCDE-FGHJK", true},
		{"herrscher device deny ABCDE-FGHJK", true},
		{"herrscher device revoke 0123", true},
		{"herrscher device list", false},
		{"herrscher mcp add docs npx docs-server", true},
		{"herrscher mcp remove docs", true},
		{"herrscher mcp restart docs", true},
		{"herrscher mcp import ./servers.json", true},
		{"herrscher mcp enable docs", true},
		{"herrscher mcp disable docs", true},
		{"herrscher mcp rule docs mcp__docs__search never", true},
		{"herrscher mcp list", false},
		{"herrscher mcp show docs", false},
		{"herrscher project add --default", false},
		{"herrscher schedule add --default", false},
		{"herrscher plugin add --default", false},
		{"herrscher health grant", false},
		{"herrscher commands grant", false},
		{"herrscher routes grant", false},
		{"herrscher usage grant", false},
		{"herrscher whoami grant", false},
		{"herrscher device list; herrscher vault set x", true},
		{"herrscher \"vault\" set x", true},
		{"herrscher vault \\\nset x", true},
	}
	for _, tc := range cases {
		req := approval.Request{Tool: "Bash", Subject: tc.subject}
		decision, _ := askDesk(unanswered, approvals, "s1", req, everyCall, approval.ModeAsk, time.Minute)
		if asked := decision != approval.Allow; asked != tc.human {
			t.Errorf("%q: human = %v, want %v", tc.subject, asked, tc.human)
		}
	}
}

func TestUnmountedVerbsStayHumanWithTheMountedTree(t *testing.T) {
	reg := productionRegistry(t)
	for _, subject := range []string{
		"herrscher session set-mode s1 bypass",
		"herrscher session create x --approvals bypass",
		"herrscher approve mode s1 bypass",
		"herrscher approve allow Bash(git push*)",
		"herrscher skill approve brief",
		"herrscher skill reject brief",
	} {
		if !approval.RequiresHuman(approval.Request{Tool: "Bash", Subject: subject}, reg.Index()) {
			t.Errorf("%q is not mounted and must need a person", subject)
		}
	}
	for _, subject := range []string{
		"herrscher session create x",
		"herrscher session list",
	} {
		if approval.RequiresHuman(approval.Request{Tool: "Bash", Subject: subject}, reg.Index()) {
			t.Errorf("%q must stay under the rules", subject)
		}
	}
}

func TestTheConnectionVerbsThatChangeAConnectionNeedAPerson(t *testing.T) {
	reg := productionRegistry(t)
	for _, subject := range []string{
		"herrscher connection add banyan:work --owner sam",
		"herrscher connection remove cedar:work",
		"herrscher connection default cedar:work",
		"herrscher connection add banyan:work --owner sam --default",
		"/usr/bin/herrscher connection default cedar:work",
	} {
		if !approval.RequiresHuman(approval.Request{Tool: "Bash", Subject: subject}, reg.Index()) {
			t.Errorf("%q is mounted and must need a person", subject)
		}
	}
}

func TestAFlagBeforeTheFamilyNeverRunsALeaf(t *testing.T) {
	reg := productionRegistry(t)
	for _, argv := range [][]string{
		{"--json", "vault", "set", "x"},
		{"vault", "--json", "set", "x"},
		{"--", "vault", "set", "x"},
	} {
		if _, err := reg.Dispatch(t.Context(), argv); err == nil {
			t.Errorf("%q ran a leaf: a flag before the family would escape the tree", argv)
		}
	}
}

func TestTheListNeverDecidesAMountedLeaf(t *testing.T) {
	reg := productionRegistry(t)
	samples := [][]string{nil, {"approvals.x"}, {"--allow-x"}, {"--host-key", "k"}}
	defaultBranchVerbs := []string{"grant"}
	mounted := 0
	leaves := reg.Index().Leaves()
	for index := range leaves {
		leaf := &leaves[index]
		if slices.Contains(defaultBranchVerbs, leaf.Path[len(leaf.Path)-1]) {
			continue
		}
		mounted++
		for _, extra := range samples {
			subject := strings.Join(append(append([]string{"herrscher"}, leaf.Path...), extra...), " ")
			if approval.RequiresHuman(approval.Request{Tool: "Bash", Subject: subject}, unmountedTree{}) {
				t.Errorf("%q is mounted and the list still decides it: the verb must leave the list", subject)
			}
		}
	}
	if mounted == 0 {
		t.Fatal("no mounted leaf in the production registry, the guard proves nothing")
	}
}
