package host

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const followProbeKind = "followprobe"

func followVerbFixture(t *testing.T, live bool, bound []string) (*state.State, *sessionTable) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default.Register(contracts.Plugin{Manifest: contracts.Manifest{Kind: followProbeKind, Category: contracts.CategoryGateway}})
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", Gateways: bound}, nil); err != nil {
		t.Fatal(err)
	}
	table := newSessionTable(clitext.NewMessages(), nil, nil)
	table.gateways = []Deps{{Gateway: kindedGateway{kind: followProbeKind}}, kindedDep("chat")}
	table.salons = &fakeSalons{}
	if live {
		table.register("alpha", newSessionDriver(clitext.NewMessages(), "alpha", nil, nil, nil, nil))
	}
	return st, table
}

func followArgs(overrides map[string]string) contracts.Input {
	args := map[string]string{paramName: "alpha", paramGateway: followProbeKind, paramFollowMode: followMirror, paramFollowLvl: audience.LevelAll}
	for key, value := range overrides {
		args[key] = value
	}
	return contracts.Input{Args: args}
}

func followReplyOf(t *testing.T, result contracts.Result) followResult {
	t.Helper()
	raw, ok := renderedOK(result, true)
	if !ok {
		t.Fatalf("follow replied %v, want a JSON document", result.Data())
	}
	var reply followResult
	if err := json.Unmarshal([]byte(raw), &reply); err != nil {
		t.Fatalf("follow reply %q: %v", raw, err)
	}
	return reply
}

func TestFollowRefusesAnUnknownModeLevelOrGateway(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	cmd := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage))
	cases := []struct {
		name      string
		overrides map[string]string
		want      error
	}{
		{"mode", map[string]string{paramFollowMode: "sideways"}, errFollowMode},
		{"level", map[string]string{paramFollowLvl: "loud"}, errFollowLevel},
		{"gateway", map[string]string{paramGateway: "nowhere"}, errFollowGateway},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := cmd.Run(context.Background(), followArgs(tc.overrides)); !errors.Is(err, tc.want) {
				t.Fatalf("follow with a bad %s = %v, want %v", tc.name, err, tc.want)
			}
		})
	}
}

func TestFollowRefusesASessionLinkedToNoPerson(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Name: "alpha"}, nil); err != nil {
		t.Fatal(err)
	}
	table := newSessionTable(clitext.NewMessages(), nil, nil)
	table.gateways = []Deps{{Gateway: kindedGateway{kind: followProbeKind}}}
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default.Register(contracts.Plugin{Manifest: contracts.Manifest{Kind: followProbeKind, Category: contracts.CategoryGateway}})

	if _, err := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage)).Run(context.Background(), followArgs(nil)); !errors.Is(err, errFollowUnlinked) {
		t.Fatalf("follow of a session linked to no person = %v, want %v", err, errFollowUnlinked)
	}
}

func TestFollowReportsTheTypedNotifyLevelOfEachGateway(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	cmd := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage))
	if _, err := cmd.Run(context.Background(), followArgs(map[string]string{paramFollowLvl: audience.LevelAgreements})); err != nil {
		t.Fatal(err)
	}
	reply, err := cmd.Run(context.Background(), followArgs(nil))
	if err != nil {
		t.Fatal(err)
	}
	levels := followReplyOf(t, reply).Levels
	if got := levels[followProbeKind]; got != audience.LevelAll {
		t.Fatalf("the level of the probe gateway is %q after a follow at all, want %q", got, audience.LevelAll)
	}
	if len(levels) != 1 {
		t.Fatalf("levels = %v, want one entry per bound gateway", levels)
	}
}

func TestFollowReportsWhenItAppliesLiveOrAtTheNextStart(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	reply, err := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage)).Run(context.Background(), followArgs(nil))
	if err != nil {
		t.Fatal(err)
	}
	if got := followReplyOf(t, reply).AppliesAt; got != followNextStart {
		t.Fatalf("a session that is not running applies at %q, want %q", got, followNextStart)
	}

	st, table = followVerbFixture(t, true, nil)
	reply, err = sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage)).Run(context.Background(), followArgs(nil))
	if err != nil {
		t.Fatal(err)
	}
	if got := followReplyOf(t, reply).AppliesAt; got != followLive {
		t.Fatalf("a running session applies at %q, want %q", got, followLive)
	}
}

func TestUnfollowRefusesAGatewayThatDoesNotFollowTheSession(t *testing.T) {
	st, table := followVerbFixture(t, false, []string{"chat"})
	cmd := sessionLeafFor("unfollow", sessionUnfollowLeaf(testSessionLeafNames(), st, table, followLanguage))
	if _, err := cmd.Run(context.Background(), followArgs(nil)); !errors.Is(err, errFollowUnbound) {
		t.Fatalf("unfollow of an unbound gateway = %v, want %v", err, errFollowUnbound)
	}
}

func TestFollowWorksOnASessionWithoutAgent(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	cmd := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage))
	if _, err := cmd.Run(context.Background(), followArgs(nil)); err != nil {
		t.Fatalf("follow of a session without agent: %v", err)
	}
	sess := sessionOf(t, st)
	if len(sess.Gateways) != 1 || sess.Gateways[0] != followProbeKind {
		t.Fatalf("session without agent is bound to %v, want %s", sess.Gateways, followProbeKind)
	}
}
