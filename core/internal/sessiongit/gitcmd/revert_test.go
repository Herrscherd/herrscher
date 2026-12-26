package gitcmd

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit/sessiongittest"
)

const (
	trackedFile = "frame.go"
	zeroHash    = "0000000000000000000000000000000000000000"
)

func revertText(t *testing.T, key clitext.Key, path string) string {
	t.Helper()
	text, err := clitext.NewMessages().Text(i18n.English, key, clitext.Params{clitext.ParamName: "alpha", clitext.ParamPath: path})
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestSessionRevertAnswersTheFileItPutBack(t *testing.T) {
	dir := sessiongittest.Edited(t)
	hash := gitenvtest.Git(t, dir, "hash-object", "--", trackedFile)

	view, err := dispatchedView[revertedView](t, alpha(sessiongit.Session{Dir: dir}), "revert", "--name=alpha", "--path="+trackedFile, "--hash="+hash)
	if err != nil {
		t.Fatal(err)
	}
	if want := (revertedView{Session: "alpha", Path: trackedFile}); view != want {
		t.Fatalf("view = %+v, want %+v", view, want)
	}
	if got := sessiongittest.ReadFile(t, filepath.Join(dir, trackedFile)); got != "v2\n" {
		t.Fatalf("content = %q, want the last commit", got)
	}
}

func TestSessionRevertNamesTheRefusedPath(t *testing.T) {
	st := alpha(sessiongit.Session{Dir: sessiongittest.Edited(t)})
	cases := []struct {
		name string
		path string
		hash string
		key  clitext.Key
	}{
		{"leaves the checkout", "../secret.txt", zeroHash, clitext.SessionRevertBadPath},
		{"enters the git folder", ".git/config", zeroHash, clitext.SessionRevertGitDir},
		{"malformed fingerprint", trackedFile, "abc", clitext.SessionRevertBadHash},
		{"stale fingerprint", trackedFile, zeroHash, clitext.SessionRevertStale},
		{"untracked file", "missing.go", zeroHash, clitext.SessionRevertUntracked},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := dispatched(t, st, "revert", "--name=alpha", "--path="+tc.path, "--hash="+tc.hash)
			if want := revertText(t, tc.key, tc.path); err == nil || !strings.HasPrefix(err.Error(), want) {
				t.Fatalf("err = %v, want %q", err, want)
			}
		})
	}
}

func TestSessionRevertRefusesAnUnknownSession(t *testing.T) {
	st := alpha(sessiongit.Session{Dir: sessiongittest.Edited(t)})

	_, err := dispatched(t, st, "revert", "--name=ghost", "--path="+trackedFile, "--hash="+zeroHash)
	if !errors.Is(err, errNoSuchSession) {
		t.Fatalf("err = %v, want the refusal of an unknown session", err)
	}
}

func TestSessionRevertKeptFailureKeepsItsOwnKeyAndTempParam(t *testing.T) {
	const temp = ".herrscher-revert-example"
	const path = "sub/" + trackedFile
	cases := []struct {
		name string
		key  clitext.Key
		err  *sessiongit.KeptError
	}{
		{"kept", clitext.SessionRevertKept, &sessiongit.KeptError{Reason: sessiongit.ErrRevertKept, Temp: temp}},
		{"restore failed", clitext.SessionRevertRestoreFailed, &sessiongit.KeptError{Reason: sessiongit.ErrRevertRestoreFailed, Cause: sessiongit.ErrRevertFailed, Temp: temp}},
		{"late write over a stale folder", clitext.SessionRevertLateWrite, &sessiongit.KeptError{Reason: sessiongit.ErrRevertLateWrite, Cause: sessiongit.ErrRevertStale, Temp: temp}},
		{"late write over a missing file", clitext.SessionRevertLateWrite, &sessiongit.KeptError{Reason: sessiongit.ErrRevertLateWrite, Cause: fs.ErrNotExist, Temp: temp}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := speaking(i18n.English).explain(t.Context(), tc.err, revertParams("alpha", path, tc.err), revertPhrases())
			want, err := clitext.NewMessages().Text(i18n.English, tc.key, clitext.Params{clitext.ParamName: "alpha", clitext.ParamPath: path, clitext.ParamTemp: temp})
			if err != nil {
				t.Fatal(err)
			}
			if got == nil || got.Error() != want {
				t.Fatalf("error = %v, want %q", got, want)
			}
		})
	}
}
