package gitcmd

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/gitref"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit/sessiongittest"
)

func TestSessionChangesRecordedBaseIsUsed(t *testing.T) {
	dir := sessiongittest.Edited(t)
	st := alpha(sessiongit.Session{Dir: dir})
	st["gamma"] = sessiongit.Session{Name: "gamma", Dir: dir, Base: "feat"}

	out, err := runChanges(t, st, "--name=gamma", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		BaseSource string `json:"baseSource"`
		Base       string `json:"base"`
		MergeBase  string `json:"mergeBase"`
		Head       string `json:"head"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if view.BaseSource != "recorded" || view.Base != "feat" {
		t.Fatalf("view = %+v, want recorded base feat", view)
	}
	if view.MergeBase != view.Head {
		t.Fatalf("merge base %q should be HEAD %q when the recorded base is HEAD's branch", view.MergeBase, view.Head)
	}
}

func TestSessionChangesOldSessionIsInferred(t *testing.T) {
	dir := sessiongittest.Edited(t)
	st := alpha(sessiongit.Session{Dir: dir})

	out, err := runChanges(t, st, "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		BaseSource string `json:"baseSource"`
		Base       string `json:"base"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if view.BaseSource != "inferred" || view.Base != "main" {
		t.Fatalf("view = %+v, want inferred base main", view)
	}
}

func TestSessionChangesRefusesRecordedBaseLikeFlag(t *testing.T) {
	dir := sessiongittest.Edited(t)
	st := alpha(sessiongit.Session{Dir: dir})
	st["delta"] = sessiongit.Session{Name: "delta", Dir: dir, Base: "--output=x"}

	_, err := runChanges(t, st, "--name=delta", "--json")
	if !errors.Is(err, gitref.ErrLooksLikeFlag) {
		t.Fatalf("err = %v, want refusal for a base starting with a dash", err)
	}
}

func assertBaseStaleRefusal(t *testing.T, err error, name string) {
	t.Helper()
	assertLocalizedRefusal(t, err, clitext.WorktreeBaseStale, name)
}

func assertLocalizedRefusal(t *testing.T, err error, key clitext.Key, name string) {
	t.Helper()
	if err == nil {
		t.Fatalf("verb succeeded, want the %s refusal", key)
	}
	want, textErr := clitext.NewMessages().Text(i18n.English, key, clitext.Params{clitext.ParamName: name})
	if textErr != nil {
		t.Fatal(textErr)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("refusal = %q, want the localized %s text %q", err.Error(), key, want)
	}
}

func TestSessionPushRefusesAnInferredBaseWhenOriginHeadIsStale(t *testing.T) {
	work, _ := sessiongittest.Pushed(t)
	sessiongittest.StartWip(t, work)
	sessiongittest.StaleOriginHead(t, work)
	st := alpha(sessiongit.Session{Dir: work})

	_, err := runSessionPush(t, st)
	assertBaseStaleRefusal(t, err, "alpha")
}

func TestSessionGitRefusesAnInferredBaseWhenOriginHeadIsStale(t *testing.T) {
	work, _ := sessiongittest.Pushed(t)
	sessiongittest.StaleOriginHead(t, work)
	st := alpha(sessiongit.Session{Dir: work})

	_, err := runSessionGit(t, st)
	assertBaseStaleRefusal(t, err, "alpha")
}

func TestSessionChangesRefusesAnInferredBaseWhenOriginHeadIsStale(t *testing.T) {
	dir := sessiongittest.Edited(t)
	sessiongittest.StaleOriginHead(t, dir)
	st := alpha(sessiongit.Session{Dir: dir})

	_, err := runChanges(t, st, "--name=alpha", "--json")
	assertBaseStaleRefusal(t, err, "alpha")
}
