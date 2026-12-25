package skillcmd

import (
	"regexp"
	"testing"
	"time"
)

func TestTheOperatorListsAnUnreadableRecordAndOthersDoNot(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, bob, "create", "secret", "--body="+markdown("secret", "mine"))
	b.corruptRecord(t, "secret")
	if rows := b.rows(t, local); !lists(rows, "secret") {
		t.Fatalf("the operator's list = %+v, want the unreadable record flagged", rows)
	}
	if rows := b.rows(t, alice); lists(rows, "secret") {
		t.Fatalf("a member's list = %+v, want no unreadable record", rows)
	}
}

func TestCreatingOverAnUnreadableRecordSaysTheNameIsTaken(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, bob, "create", "dup", "--body="+markdown("dup", "mine"))
	_, taken := b.run(t, alice, "create", "dup", "--body="+markdown("dup", "other"))
	b.corruptRecord(t, "dup")
	_, corrupt := b.run(t, alice, "create", "dup", "--body="+markdown("dup", "other"))
	if taken == nil || corrupt == nil {
		t.Fatalf("create over a skill = %v, over an unreadable record = %v, want both refused", taken, corrupt)
	}
	if corrupt.Error() != taken.Error() {
		t.Fatalf("create over an unreadable record = %q, want the same refusal as a taken name %q", corrupt, taken)
	}
}

func TestAVisibleSkillWithUnreadableContentStaysListed(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "broken", "--body="+markdown("broken", "one"))
	b.mustRun(t, alice, "create", "fine", "--body="+markdown("fine", "two"))
	b.loseContent(t, "broken")
	rows := b.rows(t, alice)
	if !lists(rows, "fine") {
		t.Fatalf("the list = %+v, want fine kept when broken has unreadable content", rows)
	}
	if broken := rowNamed(t, rows, "broken"); !broken.Unreadable {
		t.Fatalf("broken = %+v, want the row flagged unreadable", broken)
	}
}

func TestShowAndVersionsCarryRFC3339DatesAndTheDigest(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "team", "--body="+markdown("team", "one"))
	var shown map[string]any
	b.decode(t, &shown, alice, "show", "team")
	assertRFC3339AndDigest(t, shown)
	var versions []map[string]any
	b.decode(t, &versions, alice, "versions", "team")
	if len(versions) != 1 {
		t.Fatalf("versions = %+v, want one", versions)
	}
	assertRFC3339AndDigest(t, versions[0])
	text := b.mustRun(t, alice, "show", "team")
	if !regexp.MustCompile(`\d{4}-\d{2}-\d{2} \d{2}:\d{2}`).MatchString(text) {
		t.Fatalf("show text = %q, want a short date", text)
	}
}

func assertRFC3339AndDigest(t *testing.T, data map[string]any) {
	t.Helper()
	at, ok := data["at"].(string)
	if !ok {
		t.Fatalf("at = %v, want a string", data["at"])
	}
	if _, err := time.Parse(time.RFC3339, at); err != nil {
		t.Fatalf("at = %q is not RFC 3339: %v", at, err)
	}
	if digest, ok := data["digest"].(string); !ok || digest == "" {
		t.Fatalf("data = %v, want a digest", data)
	}
}
