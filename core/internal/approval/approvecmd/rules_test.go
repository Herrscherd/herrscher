package approvecmd_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvecmd"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestASessionChangesItsOwnRulesUnlessItNamesAnother(t *testing.T) {
	rig := newRig(t, i18n.English)
	ctx := authz.WithPrincipal(t.Context(), authz.SessionPrincipal("s1"))
	if _, err := rig.run(ctx, i18n.English, "rule", "allow Read(*)"); err != nil {
		t.Fatal(err)
	}
	if got := rig.rules.bound["s1"]; len(got) != 1 || len(rig.rules.standing) != 0 {
		t.Fatalf("rules of the session = %v, of everyone = %v", got, rig.rules.standing)
	}
	if shown, err := rig.run(ctx, i18n.English, "rules"); err != nil || !strings.Contains(shown, "allow Read(*)") {
		t.Fatalf("rules = %q, %v", shown, err)
	}
	if _, err := rig.run(ctx, i18n.English, "rule", "allow Read(*)", "--session", "s2"); !errors.Is(err, errOutOfReach) {
		t.Fatalf("a rule on another session: %v", err)
	}
}

func TestARefusedRuleIsShownEscaped(t *testing.T) {
	rig := newRig(t, i18n.English)
	const unknown = "deny Bash(\x1b[2Jls)"
	for _, rule := range []string{lockedRule, unknown} {
		_, err := rig.run(t.Context(), i18n.English, "rule", "--rm", rule)
		if err == nil {
			t.Fatalf("%q is removed", rule)
		}
		if strings.ContainsRune(err.Error(), '\x1b') {
			t.Errorf("the refusal shows %q, want its control characters escaped", err)
		}
	}
	_, err := rig.run(t.Context(), i18n.English, "rule", "--rm", lockedRule)
	if locked, ok := errors.AsType[*approval.LockedRuleError](err); !ok || locked.Rule != lockedRule {
		t.Errorf("err = %v, want the locked rule refusal", err)
	}
}

func TestARuleCommandNamesARuleAndAKnownSession(t *testing.T) {
	rig := newRig(t, i18n.English)
	if _, err := rig.run(t.Context(), i18n.English, "rule"); !errors.Is(err, approvecmd.ErrNoRuleNamed) {
		t.Errorf("no rule: %v", err)
	}
	if _, err := rig.run(t.Context(), i18n.English, "rule", "allow Read(*)", "--session", "ghost"); !errors.Is(err, errUnknownSession) {
		t.Errorf("unknown session: %v", err)
	}
}
