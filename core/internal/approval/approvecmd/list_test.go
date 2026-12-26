package approvecmd_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvecmd"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestTheListGivesTheOldestFirstWithItsDeadlineInUTC(t *testing.T) {
	high := approval.RiskHigh
	deadline := time.Date(2026, 12, 21, 12, 0, 0, 999, time.FixedZone("UTC+2", 2*60*60))
	rig := newRig(t, i18n.French)
	rig.questions.pending = []approvecmd.Pending{
		{ID: "c3", Session: "s1", Tool: "Bash", Subject: "make lint", Age: time.Minute, Deadline: deadline},
		{ID: "b2", Session: "s1", Tool: "Bash", Subject: "make test", Age: time.Minute, Deadline: deadline, Risk: &high},
		{ID: "a1", Session: "s1", Tool: "Bash", Subject: "make", Age: time.Hour, Deadline: deadline},
	}
	rows := strings.Split(rig.must(t, i18n.French, "list"), "\n")
	if len(rows) != 3 {
		t.Fatalf("rows = %q, want three", rows)
	}
	for index, wanted := range [][]string{{"a1", "risque inconnu"}, {"b2", "risque élevé"}, {"c3", "risque inconnu"}} {
		for _, want := range append(wanted, "échéance 2026-12-21T10:00:00Z") {
			if !strings.Contains(rows[index], want) {
				t.Errorf("row %d = %q, want it to contain %q", index, rows[index], want)
			}
		}
	}
	listed := rig.must(t, i18n.English, "list", "--json")
	if !strings.Contains(listed, `"risk":null`) || !strings.Contains(listed, `"deadline":"2026-12-21T10:00:00Z"`) {
		t.Fatalf("list --json = %s, want the unknown risk as null and the deadline in UTC", listed)
	}
}

func TestTheListNamesEveryRiskApartFromUnknown(t *testing.T) {
	rig := newRig(t, i18n.English)
	rig.questions.pending = []approvecmd.Pending{{ID: "a1"}}
	seen := map[string]bool{rig.must(t, i18n.English, "list"): true}
	for _, risk := range approval.Risks() {
		rig.questions.pending = []approvecmd.Pending{{ID: "a1", Risk: &risk}}
		shown := rig.must(t, i18n.English, "list")
		if seen[shown] {
			t.Errorf("risk %s is listed as %q, like another one", risk, shown)
		}
		seen[shown] = true
	}
}

func TestTheListShowsACallToWhoMaySeeItsSessionOrAnswerIt(t *testing.T) {
	desk := deskWithACallOf(t, "s1")
	answerer := approval.Answerer{}
	rig := newRig(t, i18n.English, func(needs *approvecmd.Needs) {
		needs.Desk = desk
		needs.Answerer = func(context.Context) approval.Answerer { return answerer }
	})
	for _, seen := range []struct {
		name    string
		session string
		holder  authz.Holder
		listed  bool
	}{
		{"the session itself", "s1", authz.Holder{}, true},
		{"another session, even with an answering role", "s2", authz.Human(authz.RoleOwner), false},
		{"a person who may answer", "", authz.Human(authz.RoleOperator), true},
		{"a person who may not answer", "", authz.Human(authz.RoleMember), false},
	} {
		answerer = approval.Answerer{Holder: seen.holder}
		ctx := t.Context()
		if seen.session != "" {
			ctx = authz.WithPrincipal(ctx, authz.SessionPrincipal(seen.session))
		}
		shown, err := rig.run(ctx, i18n.English, "list", "--json")
		if err != nil {
			t.Fatalf("%s: %v", seen.name, err)
		}
		if listed := strings.Contains(shown, `"id":"a1"`); listed != seen.listed {
			t.Errorf("%s: list = %s", seen.name, shown)
		}
	}
}

func TestGrantedCountsTheApprovalsOfTheDay(t *testing.T) {
	rig := newRig(t, i18n.English)
	rig.settings.granted = 2
	if shown := rig.must(t, i18n.English, "granted"); shown != "2" {
		t.Errorf("granted = %q, want 2", shown)
	}
	if shown := rig.must(t, i18n.English, "granted", "--json"); shown != `{"granted":2,"remote":0}` {
		t.Errorf("granted --json = %s, want the known zero remote shown", shown)
	}
	rig.settings.remote = 1
	if shown := rig.must(t, i18n.English, "granted", "--json"); shown != `{"granted":2,"remote":1}` {
		t.Errorf("granted --json = %s, want the remote count", shown)
	}
	if want := time.Date(2026, 12, 21, 23, 0, 0, 0, time.UTC); !rig.settings.day.Equal(want) {
		t.Errorf("counted the day of %s, want %s", rig.settings.day, want)
	}
}

func TestTheListGivesTheRuleAllowAlwaysWouldWrite(t *testing.T) {
	desk := deskWithACallOf(t, "s1")
	rig := newRig(t, i18n.English, func(needs *approvecmd.Needs) {
		needs.Desk = desk
		needs.Answerer = func(context.Context) approval.Answerer {
			return approval.Answerer{Holder: authz.Human(authz.RoleOperator)}
		}
	})
	shown := rig.must(t, i18n.English, "list", "--json")
	if !strings.Contains(shown, `"always_rule":"allow Bash(make)"`) {
		t.Fatalf("list --json = %s, want the always rule of the call", shown)
	}
}
