package localreviewcmd

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/localreview"
)

var errNoSuchSession = errors.New("no such session")

type alphaOnly struct {
	alpha localreview.Session
}

func (a *alphaOnly) Reviewed(session string) (localreview.Session, bool) {
	return a.alpha, session == "alpha"
}

func (a *alphaOnly) ChangeNotes(_ string, change func(localreview.Notes) (localreview.Notes, error)) error {
	notes, err := change(a.alpha.Notes)
	if err == nil {
		a.alpha.Notes = notes
	}
	return err
}

func (a *alphaOnly) RecordPreReview(_ string, review localreview.PreReview) error {
	a.alpha.PreReview = &review
	return nil
}

type stage struct {
	sessions *alphaOnly
	registry *cli.Registry
	language i18n.Language
	fault    error
}

func newStage(t *testing.T, language i18n.Language) *stage {
	t.Helper()
	built := &stage{sessions: &alphaOnly{alpha: localreview.Session{Name: "alpha"}}, registry: cli.NewRegistry(clitext.NewMessages()), language: language}
	declared, err := SessionCommands(Needs{
		Messages: clitext.NewMessages(),
		Language: func() i18n.Language { return language },
		Desk: localreview.NewDesk(localreview.Needs{
			Sessions: built.sessions,
			Head:     func(context.Context, string) (string, error) { return "abc", built.fault },
			Clock:    func() time.Time { return time.Date(2026, time.March, 3, 12, 0, 0, 0, time.UTC) },
		}),
		UnknownSession: func(string) error { return errNoSuchSession },
	})
	if err != nil {
		t.Fatal(err)
	}
	var failures []error
	family := command.Family(cli.TreeName("session", &failures), contracts.RoleOperator, declared...).Stewards(command.SessionAll)
	if err := errors.Join(append(failures, built.registry.MountNative(family))...); err != nil {
		t.Fatal(err)
	}
	return built
}

func (s *stage) run(t *testing.T, caller authz.Principal, args ...string) (string, error) {
	t.Helper()
	argv := append([]string{"session"}, args...)
	res, err := s.registry.Dispatch(authz.WithPrincipal(t.Context(), caller), argv)
	if err != nil {
		return "", err
	}
	return cli.Render(clitext.NewMessages(), res, nil, s.registry.WantsJSON(argv), s.language)
}

func (s *stage) must(t *testing.T, caller authz.Principal, args ...string) string {
	t.Helper()
	out, err := s.run(t, caller, args...)
	if err != nil {
		t.Fatalf("session %v: %v", args, err)
	}
	return out
}

func operator() authz.Principal {
	return authz.Principal{ID: authz.LocalPrincipal}
}

func comment(extra ...string) []string {
	return append([]string{"comment", "add", "--name=alpha"}, extra...)
}

func TestAThreadIsWrittenAnsweredAndResolved(t *testing.T) {
	st := newStage(t, i18n.English)
	added := st.must(t, operator(), comment("--path=frame.go", "--line=2", "--body=check this")...)
	if !strings.Contains(added, "c1") || !strings.Contains(added, "alpha") {
		t.Errorf("add answered %q, want the comment and its session named", added)
	}
	if replied := st.must(t, authz.SessionPrincipal("alpha"), "comment", "reply", "--name=alpha", "--comment=c1", "--body=done"); !strings.Contains(replied, "c1") {
		t.Errorf("reply answered %q, want the comment named", replied)
	}
	if resolved := st.must(t, operator(), "comment", "resolve", "--name=alpha", "--comment=c1"); !strings.Contains(resolved, "c1") {
		t.Errorf("resolve answered %q, want the comment named", resolved)
	}
	listed := st.must(t, operator(), "comment", "list", "--name=alpha", "--json")
	for _, part := range []string{`"session":"alpha"`, `"path":"frame.go"`, `"line":2`, `"body":"check this"`, `"body":"done"`, `"resolved":true`} {
		if !strings.Contains(listed, part) {
			t.Errorf("list = %s, want %s", listed, part)
		}
	}
}

func TestASessionWithoutACommentListsAnEmptyArray(t *testing.T) {
	if listed := newStage(t, i18n.English).must(t, operator(), "comment", "list", "--name=alpha", "--json"); !strings.Contains(listed, `"comments":[]`) {
		t.Errorf("list = %s, want an empty array", listed)
	}
}

func TestAPreReviewIsRecorded(t *testing.T) {
	st := newStage(t, i18n.English)
	if recorded := st.must(t, operator(), "pre-review", "--name=alpha", "--axes=bugs=0"); !strings.Contains(recorded, "alpha") {
		t.Errorf("pre-review answered %q, want the session named", recorded)
	}
	if kept := st.sessions.alpha.PreReview; kept == nil || kept.Commit != "abc" || len(kept.Axes) != 1 {
		t.Errorf("recorded %+v, want one axis at abc", kept)
	}
}

func TestEveryRefusalIsToldInTheLanguageOfTheOperator(t *testing.T) {
	preReview := []string{"pre-review", "--name=alpha", "--axes=bugs=0"}
	named := clitext.Params{clitext.ParamName: "alpha"}
	cases := map[string]struct {
		caller authz.Principal
		fault  error
		args   []string
		cause  error
		key    clitext.Key
		params clitext.Params
	}{
		"another machine": {operator(), localreview.ErrRemote, preReview, localreview.ErrRemote, clitext.SessionPreReviewRemote, named},
		"no worktree":     {operator(), localreview.ErrNoWorktree, preReview, localreview.ErrNoWorktree, clitext.SessionPreReviewNoDir, named},
		"unread commit":   {operator(), localreview.ErrUnreadable, preReview, localreview.ErrUnreadable, clitext.SessionChangesGit, named},
		"other agent": {
			authz.SessionPrincipal("beta"), nil, comment("--path=x.go", "--line=1", "--body=note"),
			localreview.ErrOtherAgent, clitext.SessionCommentOtherAgent, named,
		},
		"path outside": {
			operator(), nil, comment("--path=../x.go", "--line=1", "--body=note"),
			localreview.ErrPath, clitext.SessionCommentPath,
			clitext.Params{clitext.ParamPath: "../x.go"},
		},
		"line that is no number": {operator(), nil, comment("--path=x.go", "--line=two", "--body=note"), localreview.ErrLine, clitext.SessionCommentLine, nil},
		"blank text":             {operator(), nil, comment("--path=x.go", "--line=1", "--body= "), localreview.ErrEmpty, clitext.SessionCommentEmpty, nil},
		"long text": {
			operator(), nil, comment("--path=x.go", "--line=1", "--body="+strings.Repeat("x", localreview.MaxCommentBytes+1)),
			localreview.ErrTooLong, clitext.SessionCommentBody,
			clitext.Params{clitext.ParamMax: "4000"},
		},
		"missing comment": {
			operator(), nil,
			[]string{"comment", "resolve", "--name=alpha", "--comment=c9"},
			localreview.ErrMissing, clitext.SessionCommentMissing,
			clitext.Params{clitext.ParamID: "c9"},
		},
	}
	for name, tc := range cases {
		for _, language := range []i18n.Language{i18n.English, i18n.French} {
			t.Run(name, func(t *testing.T) {
				st := newStage(t, language)
				st.fault = tc.fault
				_, err := st.run(t, tc.caller, tc.args...)
				assertRefusal(t, err, tc.cause, clitext.NewMessages().Line(language, tc.key, tc.params))
			})
		}
	}
}

func assertRefusal(t *testing.T, err, cause error, want string) {
	t.Helper()
	if !errors.Is(err, cause) {
		t.Fatalf("got %v, want %v", err, cause)
	}
	if err.Error() != want {
		t.Errorf("told %q, want %q", err, want)
	}
}

func TestAnAgentIsToldItCannotCloseAPersonsThread(t *testing.T) {
	st := newStage(t, i18n.French)
	st.must(t, operator(), comment("--path=x.go", "--line=1", "--body=note")...)
	_, err := st.run(t, authz.SessionPrincipal("alpha"), "comment", "resolve", "--name=alpha", "--comment=c1")
	assertRefusal(t, err, localreview.ErrPersonThread, clitext.NewMessages().Line(i18n.French, clitext.SessionCommentPerson, nil))
}

func TestAFullSessionTellsItsLimit(t *testing.T) {
	st := newStage(t, i18n.English)
	st.sessions.alpha.Notes.Comments = make([]localreview.Comment, localreview.MaxMessages)
	_, err := st.run(t, operator(), comment("--path=x.go", "--line=1", "--body=note")...)
	limit := clitext.NewMessages().Line(i18n.English, clitext.SessionCommentLimit, clitext.Params{clitext.ParamName: "alpha", clitext.ParamMax: "400"})
	assertRefusal(t, err, localreview.ErrLimit, limit)
}

func TestMalformedAxesAreQuotedBack(t *testing.T) {
	_, err := newStage(t, i18n.English).run(t, operator(), "pre-review", "--name=alpha", "--axes=nonsense")
	if _, malformed := errors.AsType[*localreview.AxesError](err); malformed || err == nil || !strings.Contains(err.Error(), "nonsense") {
		t.Fatalf("got %v, want the axes quoted in the refusal", err)
	}
}

func TestAnUnknownSessionIsRefusedInTheWordsOfTheHost(t *testing.T) {
	st := newStage(t, i18n.English)
	for _, args := range [][]string{
		{"comment", "list", "--name=ghost"},
		{"comment", "resolve", "--name=ghost", "--comment=c1"},
		{"pre-review", "--name=ghost", "--axes=bugs=0"},
	} {
		if _, err := st.run(t, operator(), args...); !errors.Is(err, errNoSuchSession) {
			t.Errorf("session %v: got %v, want the refusal of the host", args, err)
		}
	}
}
