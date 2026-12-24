package organisationcmd_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
)

const personal = "testbackend:perso"

func usageDesk(t *testing.T) *desk {
	t.Helper()
	opened := acmeDesk(t)
	opened.ownsConnection(t)
	opened.turns = []organisation.Turn{
		{Person: admin, Connection: connection, In: 100, Out: 10, Cost: 2},
		{Person: member, Connection: connection, In: 40, Out: 4, Cost: 1},
		{Person: member, Connection: personal, In: 999, Out: 9, Cost: 50},
	}
	return opened
}

func TestAnAdministratorReadsEachConnectionAndMember(t *testing.T) {
	text := usageDesk(t).must(t, admin, "org", "usage", acme)
	for _, want := range []string{"connection " + connection + ": 2 calls", "member " + admin + ": 1 calls", "member " + member + ": 1 calls"} {
		if !strings.Contains(text, want) {
			t.Errorf("report %q lacks %q", text, want)
		}
	}
	if strings.Contains(text, personal) {
		t.Errorf("report %q names a connection the organisation does not own", text)
	}
}

func TestAnAdministratorReadsOneMember(t *testing.T) {
	text := usageDesk(t).must(t, admin, "org", "usage", acme, "--member", member)
	if strings.Contains(text, "member "+admin+":") || !strings.Contains(text, "member "+member+": 1 calls") {
		t.Fatalf("report %q does not show %s alone", text, member)
	}
}

func TestAMemberReadsTheirOwnTurnsAlone(t *testing.T) {
	for _, more := range [][]string{nil, {"--member", member}} {
		text := usageDesk(t).must(t, member, append([]string{"org", "usage", acme}, more...)...)
		if !strings.Contains(text, "member "+member+": 1 calls") {
			t.Errorf("report %q lacks their own line", text)
		}
		if strings.Contains(text, admin) || strings.Contains(text, "connection ") {
			t.Errorf("report %q shows more than their own turns", text)
		}
	}
}

func TestTheUsageOfAnotherIsForAnAdministrator(t *testing.T) {
	opened := usageDesk(t)
	if _, err := opened.as(t, member, "org", "usage", acme, "--member", admin); !errors.Is(err, organisation.ErrRole) {
		t.Errorf("a member = %v, want ErrRole", err)
	}
	if _, err := opened.as(t, "carol", "org", "usage", acme); !errors.Is(err, organisation.ErrNotMember) {
		t.Errorf("a stranger = %v, want ErrNotMember", err)
	}
}

func TestTheUsageCoversThePeriodAsked(t *testing.T) {
	opened := usageDesk(t)
	opened.must(t, admin, "org", "usage", acme, "--range", "7d")
	if opened.period != "7d" {
		t.Fatalf("period = %q, want 7d", opened.period)
	}
}

func TestAnEmptyFilterIsRefused(t *testing.T) {
	opened := usageDesk(t)
	for _, flag := range []string{"--member=", "--range="} {
		_, err := opened.as(t, admin, "org", "usage", acme, flag)
		requireKey(t, err, clitext.HostFaultUsageEmptyValue)
	}
}

func TestNoTurnIsSaid(t *testing.T) {
	text := acmeDesk(t).must(t, admin, "org", "usage", acme)
	if text == "" || strings.Contains(text, "connection ") {
		t.Fatalf("report = %q, want the empty message alone", text)
	}
}

func TestTheUsageKeepsItsWireNames(t *testing.T) {
	raw := usageDesk(t).must(t, member, "org", "usage", acme, "--json")
	var got struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("%v in %q", err, raw)
	}
	if _, told := got.Data["connections"]; told || got.Data["org"] != acme {
		t.Fatalf("report = %v, want acme and no connection", got.Data)
	}
	rows, listed := got.Data["members"].([]any)
	if !listed || len(rows) != 1 {
		t.Fatalf("members = %v, want one line", got.Data["members"])
	}
	line, keyed := rows[0].(map[string]any)
	if !keyed {
		t.Fatalf("member = %v, want an object", rows[0])
	}
	for name, want := range map[string]any{"key": member, "calls": 1.0, "in": 40.0, "out": 4.0, "cost": 1.0} {
		if line[name] != want {
			t.Errorf("%s = %v, want %v", name, line[name], want)
		}
	}
}
