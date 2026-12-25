package rtk

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type workplace struct {
	project string
	home    string
	calls   string
}

func atWork(t *testing.T) workplace {
	t.Helper()
	place := workplace{project: t.TempDir(), home: t.TempDir(), calls: filepath.Join(t.TempDir(), "calls")}
	t.Setenv("PATH", filepath.Dir(fakeRTK(t, "echo call >> "+place.calls+"\nexit 1")))
	t.Setenv("HOME", place.home)
	t.Chdir(place.project)
	return place
}

func (w workplace) assertRTKNeverRan(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(w.calls); err == nil {
		t.Fatal("rtk was executed")
	}
}

func TestAListedCommandIsRewrittenToCondenseWithItsArgv(t *testing.T) {
	for _, tt := range []struct{ command, want string }{
		{command: "rg foo", want: " condense --filter rg -- rg foo"},
		{command: "git diff --stat", want: " condense --filter git-diff -- git diff --stat"},
	} {
		t.Run(tt.command, func(t *testing.T) {
			place := atWork(t)
			got, ok := Rewrite(tt.command)
			if !ok || !strings.HasSuffix(got, tt.want) {
				t.Fatalf("Rewrite(%q) = %q, %v, want it to end with %q", tt.command, got, ok, tt.want)
			}
			place.assertRTKNeverRan(t)
		})
	}
}

func TestACommandIsLeftAsWritten(t *testing.T) {
	for _, tt := range []struct {
		name    string
		command string
		prepare func(t *testing.T, place workplace)
	}{
		{name: "it is not listed", command: "ls -la", prepare: func(*testing.T, workplace) {}},
		{name: "a rule of the project holds it", command: "rg foo", prepare: func(t *testing.T, place workplace) {
			t.Helper()
			writeSettings(t, place.project, `{"held":["rg foo"]}`)
		}},
		{name: "a rule of the operator holds it", command: "rg foo", prepare: func(t *testing.T, place workplace) {
			t.Helper()
			writeSettings(t, place.home, `{"held":["rg foo"]}`)
		}},
		{name: "the operator runs their own hook", command: "rg foo", prepare: func(t *testing.T, place workplace) {
			t.Helper()
			writeSettings(t, place.project, `{"hooks":["rtk hook run"]}`)
		}},
		{name: "rtk is not installed", command: "rg foo", prepare: func(t *testing.T, _ workplace) {
			t.Helper()
			t.Setenv("PATH", t.TempDir())
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			place := atWork(t)
			tt.prepare(t, place)
			if got, ok := Rewrite(tt.command); ok {
				t.Fatalf("Rewrite(%q) = %q, want the command left as written", tt.command, got)
			}
			place.assertRTKNeverRan(t)
		})
	}
}

func TestTheCondensedCommandQuotesEachWord(t *testing.T) {
	got := condensed("/opt/it's/herrscher", Plan{Filter: "rg", Argv: []string{"rg", "it's", "$HOME"}})
	want := `'/opt/it'\''s/herrscher' condense --filter rg -- rg 'it'\''s' '$HOME'`
	if got != want {
		t.Fatalf("condensed = %s\nwant %s", got, want)
	}
}
