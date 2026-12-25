package skilllibrary

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func standingsWhen(t *testing.T, dir, condition string, names ...string) ([]Standing, error) {
	t.Helper()
	lib, _ := libraryWithSkills(t, names...)
	uses := make([]Activation, 0, len(names))
	for _, name := range names {
		uses = append(uses, Activation{Name: name, Condition: condition})
	}
	return Standings(lib, uses, dir, anyoneVisible)
}

func TestStandingsReportsEveryConditionOfAnUnreadableDirectoryAsUnknown(t *testing.T) {
	standings, err := standingsWhen(t, unreadableConditionDir(t), "*.md", "api", "web")
	if err == nil {
		t.Fatal("err = nil, want the unreadable directory reported")
	}
	for _, name := range []string{"api", "web"} {
		if got := standingNamed(t, standings, name).Reason; got != ReasonConditionUnknown {
			t.Errorf("reason of %s = %v, want ReasonConditionUnknown", name, got)
		}
		if !strings.Contains(err.Error(), "condition of skill "+name) {
			t.Errorf("err = %v, want it to name %s", err, name)
		}
	}
}

func TestStandingsReportsAConditionThroughAnUnreadableSubdirectoryAsUnknown(t *testing.T) {
	for _, condition := range []string{"sub/*.md", "*/a.md", "sub/a.md"} {
		t.Run(condition, func(t *testing.T) {
			session := t.TempDir()
			writeFile(t, filepath.Join(session, "sub", "a.md"))
			hideFromOwner(t, filepath.Join(session, "sub"))
			standings, err := standingsWhen(t, session, condition, "web")
			if !errors.Is(err, fs.ErrPermission) {
				t.Fatalf("err = %v, want ErrPermission", err)
			}
			if got := standings[0].Reason; got != ReasonConditionUnknown {
				t.Fatalf("reason = %v, want ReasonConditionUnknown", got)
			}
		})
	}
}

func TestStandingsActivatesASkillThatMatchesBesideAnUnreadableSubdirectory(t *testing.T) {
	session := t.TempDir()
	writeFile(t, filepath.Join(session, "closed", "a.md"))
	writeFile(t, filepath.Join(session, "docs", "a.md"))
	hideFromOwner(t, filepath.Join(session, "closed"))
	standings, err := standingsWhen(t, session, "*/a.md", "web")
	if err != nil {
		t.Fatal(err)
	}
	if got := standings[0].Reason; got != ReasonActive {
		t.Fatalf("reason = %v, want ReasonActive", got)
	}
}

func TestStandingsReadsAConditionNothingCanMatchAsUnmet(t *testing.T) {
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, "a.md"))
	session := t.TempDir()
	writeFile(t, filepath.Join(session, "plain"))
	for link, target := range map[string]string{"out": outside, "loop": "loop", "dangling": "nowhere"} {
		if err := os.Symlink(target, filepath.Join(session, link)); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}
	for _, condition := range []string{"absent/*.md", "absent", "plain/*.md", "plain/a.md", "out/*.md", "out/a.md", "loop/*.md", "loop/a.md", "dangling", "*/a.md", strings.Repeat("n", 300), strings.Repeat("n", 300) + "/*.md", "a:b|c.md"} {
		t.Run(condition, func(t *testing.T) {
			standings, err := standingsWhen(t, session, condition, "web")
			if err != nil {
				t.Fatalf("err = %v, want none", err)
			}
			if got := standings[0].Reason; got != ReasonConditionUnmet {
				t.Fatalf("reason = %v, want ReasonConditionUnmet", got)
			}
		})
	}
}

func TestStandingsReadsAMissingSessionDirectoryAsUnmet(t *testing.T) {
	standings, err := standingsWhen(t, filepath.Join(t.TempDir(), "gone"), "*.md", "api", "web")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"api", "web"} {
		if got := standingNamed(t, standings, name).Reason; got != ReasonConditionUnmet {
			t.Errorf("reason of %s = %v, want ReasonConditionUnmet", name, got)
		}
	}
}
