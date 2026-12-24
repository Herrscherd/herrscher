package host

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func skillTestCorruptRecord(t *testing.T, st *state.State, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(skillLibraryRoot(st.Path()), name, "skill.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func skillTestReplaceRecordByDirectory(t *testing.T, st *state.State, name string) {
	t.Helper()
	record := filepath.Join(skillLibraryRoot(st.Path()), name, "skill.json")
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(record, 0o700); err != nil {
		t.Fatal(err)
	}
}

func skillTestCorruptContent(t *testing.T, st *state.State, name string) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(skillLibraryRoot(st.Path()), name, "versions", "1")); err != nil {
		t.Fatal(err)
	}
}

func skillTestJSONRows(ctx context.Context, t *testing.T, st *state.State) []skillRow {
	t.Helper()
	listing, err := librarySkillsFor(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	return append(listing.rows, listing.unreadableRows()...)
}

func containsSkillName(rows []skillRow, name string) bool {
	for i := range rows {
		if rows[i].Name == name {
			return true
		}
	}
	return false
}

func TestTheOperatorListsAnUnreadableRecordAndOthersDoNot(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestBob, "skill", "create", "secret", "--body="+skillTestBody("secret", "mine"))
	skillTestCorruptRecord(t, st, "secret")
	if rows := skillTestJSONRows(principalCtx(t, authz.LocalPrincipal), t, st); !containsSkillName(rows, "secret") {
		t.Fatalf("the operator's list = %+v, want the unreadable record flagged", rows)
	}
	if rows := skillTestJSONRows(principalCtx(t, skillTestAlice), t, st); containsSkillName(rows, "secret") {
		t.Fatalf("a member's list = %+v, want no unreadable record", rows)
	}
}

func TestCreatingOverAnUnreadableRecordSaysTheNameIsTaken(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestBob, "skill", "create", "dup", "--body="+skillTestBody("dup", "mine"))
	_, taken := skillTestRun(t, h, skillTestAlice, "skill", "create", "dup", "--body="+skillTestBody("dup", "other"))
	skillTestCorruptRecord(t, st, "dup")
	_, corrupt := skillTestRun(t, h, skillTestAlice, "skill", "create", "dup", "--body="+skillTestBody("dup", "other"))
	if taken == nil || corrupt == nil {
		t.Fatalf("create over a skill = %v, over an unreadable record = %v, want both refused", taken, corrupt)
	}
	if corrupt.Error() != taken.Error() {
		t.Fatalf("create over an unreadable record = %q, want the same refusal as a taken name %q", corrupt, taken)
	}
}

func TestAVisibleSkillWithUnreadableContentStaysListed(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "broken", "--body="+skillTestBody("broken", "one"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "fine", "--body="+skillTestBody("fine", "two"))
	skillTestCorruptContent(t, st, "broken")
	rows := skillTestJSONRows(principalCtx(t, skillTestAlice), t, st)
	if !containsSkillName(rows, "fine") {
		t.Fatalf("the list = %+v, want fine kept when broken has unreadable content", rows)
	}
	for i := range rows {
		if row := &rows[i]; row.Name == "broken" && !row.Unreadable {
			t.Fatalf("broken = %+v, want the row flagged unreadable", row)
		}
	}
}

func TestShowAndVersionsCarryRFC3339DatesAndTheDigest(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "team", "--body="+skillTestBody("team", "one"))
	var shown map[string]any
	skillTestDecode(t, h, &shown, "skill", "show", "team")
	assertRFC3339AndDigest(t, shown)
	var versions []map[string]any
	skillTestDecode(t, h, &versions, "skill", "versions", "team")
	if len(versions) != 1 {
		t.Fatalf("versions = %+v, want one", versions)
	}
	assertRFC3339AndDigest(t, versions[0])
	text := skillTestMustRun(t, h, skillTestAlice, "skill", "show", "team")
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
