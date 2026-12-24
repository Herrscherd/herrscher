package approvecmd_test

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvecmd"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestASettingThatChangesWakesTheTurnsItHeldBack(t *testing.T) {
	rig := newRig(t, i18n.English)
	rig.must(t, i18n.English, "defaults", "--day-cost", "5")
	rig.must(t, i18n.English, "defaults", "--day-cost", "5")
	rig.must(t, i18n.English, "defaults")
	if rig.settings.defaults.DayCost != 5 || rig.resumed != 1 {
		t.Fatalf("day cost = %v, resumed %d times, want once", rig.settings.defaults.DayCost, rig.resumed)
	}
}

func TestTheDefaultsNameWhereTheLearnedSkillsSettingComesFrom(t *testing.T) {
	override := ""
	rig := newRig(t, i18n.English, func(needs *approvecmd.Needs) {
		needs.LearnedSkills = func() (string, string) { return "LEARNED", override }
	})
	expect := func(value, effective, source string) {
		t.Helper()
		shown := rig.must(t, i18n.English, "defaults", "--json")
		for _, want := range []string{`"learned_skills":"` + value + `"`, `"learned_skills_effective":"` + effective + `"`, `"learned_skills_source":"` + source + `"`} {
			if !strings.Contains(shown, want) {
				t.Errorf("defaults = %s, want %s", shown, want)
			}
		}
	}
	expect("default", "default", "plugin")
	rig.must(t, i18n.English, "defaults", "--learned-skills", "on")
	expect("on", "on", "daemon")
	override = "off"
	expect("on", "off", "environment")
	if shown := rig.must(t, i18n.English, "defaults"); !strings.Contains(shown, "LEARNED") {
		t.Errorf("defaults = %q, want the variable that overrides the setting", shown)
	}
}

func TestQuietHoursAreActiveAtTheTimeOfTheClock(t *testing.T) {
	rig := newRig(t, i18n.English)
	if shown := rig.must(t, i18n.English, "quiet", "--from", "22:00", "--to", "07:00", "--json"); !strings.Contains(shown, `"quiet_active":true`) {
		t.Errorf("at 23:00 quiet = %s, want it active", shown)
	}
	if shown := rig.must(t, i18n.English, "quiet", "--from", "08:00", "--to", "09:00", "--json"); !strings.Contains(shown, `"quiet_active":false`) {
		t.Errorf("at 23:00 quiet = %s, want it inactive", shown)
	}
	if rig.must(t, i18n.English, "quiet", "--from", "off"); rig.settings.notifications.Quiet.Set {
		t.Error("off leaves the quiet hours in place")
	}
}

func TestARefusedSettingChangesNothing(t *testing.T) {
	rig := newRig(t, i18n.French)
	for _, argv := range [][]string{
		{"defaults", "--wait", "1ms"},
		{"defaults", "--mode", "sometimes"},
		{"defaults", "--subagents", "maybe"},
		{"defaults", "--learned-skills", "maybe"},
		{"quiet", "--from", "22:00"},
		{"quiet", "--from", "25:00", "--to", "07:00"},
		{"quiet", "--remind", "1s"},
	} {
		if _, err := rig.run(t.Context(), i18n.French, argv...); err == nil {
			t.Errorf("%v is accepted", argv)
		}
	}
	if rig.settings.defaults != (approval.ExecutionDefaults{}) || rig.settings.notifications != (approval.Notifications{}) || rig.resumed != 0 {
		t.Fatalf("a refused setting left %+v and %+v", rig.settings.defaults, rig.settings.notifications)
	}
}

func TestASessionChangesNoSetting(t *testing.T) {
	rig := newRig(t, i18n.English)
	ctx := authz.WithPrincipal(t.Context(), authz.SessionPrincipal("s1"))
	for _, argv := range [][]string{{"defaults"}, {"quiet"}} {
		if _, err := rig.run(ctx, i18n.English, argv...); err == nil {
			t.Errorf("%v is answered to a session", argv)
		}
	}
}
