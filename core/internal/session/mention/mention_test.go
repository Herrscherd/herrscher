package mention_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/mention"
)

var errNotYours = errors.New("not yours")

type access struct {
	locked []string
	lists  bool
}

func (a access) Writes(_ context.Context, child, _ string) error {
	if slices.Contains(a.locked, child) {
		return errNotYours
	}
	return nil
}

func (a access) Lists(context.Context) bool { return a.lists }

func (access) Refused(_ context.Context, child string, cause error) error {
	return errors.Join(errors.New("refused "+child), cause)
}

func childrenOfLead(children ...mention.Child) func(string) []mention.Child {
	return func(parent string) []mention.Child {
		if parent != "lead" {
			return nil
		}
		return children
	}
}

func route(t *testing.T, text string, attached bool, allowed access, children ...mention.Child) (mention.Route, bool, error) {
	t.Helper()
	return mention.New(childrenOfLead(children...), allowed).Route(t.Context(), "lead", text, attached)
}

func worker() mention.Child { return mention.Child{Name: "worker", Agent: "reviewer"} }

func TestAMessageThatStartsWithAnAtNameGoesToTheChildWithoutTheName(t *testing.T) {
	for text, want := range map[string]string{
		"  @reviewer relis le diff  ": "relis le diff",
		"@worker relis":               "relis",
		"@reviewer, relis":            "relis",
		"@reviewer:relis":             "relis",
		"@reviewer.relis":             "relis",
		"@reviewer,, relis":           ", relis",
	} {
		got, routed, err := route(t, text, false, access{}, worker())
		if err != nil || !routed || got != (mention.Route{Child: "worker", Text: want}) {
			t.Fatalf("%q goes to %+v routed=%t err=%v, want worker with %q", text, got, routed, err, want)
		}
	}
}

func TestAnAtNameInsideOrAloneInAMessageIsNotAMention(t *testing.T) {
	for _, text := range []string{"relis @reviewer", "bonjour @reviewer et toi", "@ relis", "@", "", "a@b.com relis", "@nobody relis"} {
		if got, routed, err := route(t, text, false, access{}, worker()); routed || err != nil {
			t.Fatalf("%q goes to %+v err=%v, want it left to the parent", text, got, err)
		}
	}
}

func TestAnExactNameWinsOverTheOneItsPunctuationCuts(t *testing.T) {
	got, routed, err := route(t, "@rev.x relis", false, access{}, mention.Child{Name: "rev"}, mention.Child{Name: "rev.x"})
	if err != nil || !routed || got != (mention.Route{Child: "rev.x", Text: "relis"}) {
		t.Fatalf("goes to %+v routed=%t err=%v, want rev.x", got, routed, err)
	}
}

func TestTwoChildrenNamedTheSameAreAmbiguous(t *testing.T) {
	_, routed, err := route(t, "@reviewer relis", false, access{}, mention.Child{Name: "alpha", Agent: "reviewer"}, mention.Child{Name: "reviewer", Agent: "builder"})
	refusal, ok := errors.AsType[*mention.AmbiguousError](err)
	if routed || !ok || refusal.Handle != "reviewer" || !slices.Equal(refusal.Children, []string{"alpha", "reviewer"}) {
		t.Fatalf("routed=%t err=%v, want both children named", routed, err)
	}
}

func TestTheChildThatTheAuthorMayNotWriteDoesNotMakeAMentionAmbiguous(t *testing.T) {
	got, routed, err := route(t, "@reviewer relis", false, access{locked: []string{"other"}}, worker(), mention.Child{Name: "other", Agent: "reviewer"})
	if err != nil || !routed || got.Child != "worker" {
		t.Fatalf("goes to %+v routed=%t err=%v, want the only child the author may write", got, routed, err)
	}
}

func TestAMentionWithoutMessageNeedsAFile(t *testing.T) {
	_, routed, err := route(t, "@reviewer,:", false, access{}, mention.Child{Name: "reviewer,:"})
	if refusal, ok := errors.AsType[*mention.EmptyError](err); routed || !ok || refusal.Handle != "reviewer,:" {
		t.Fatalf("routed=%t err=%v, want an empty mention refused", routed, err)
	}
	got, routed, err := route(t, "@reviewer", true, access{}, worker())
	if err != nil || !routed || got != (mention.Route{Child: "worker"}) {
		t.Fatalf("goes to %+v routed=%t err=%v, want the file for worker", got, routed, err)
	}
}

func TestAChildTheAuthorMayNotWriteIsNamedOnlyToThoseWhoListTheSessions(t *testing.T) {
	_, routed, err := route(t, "@reviewer relis", false, access{locked: []string{"worker"}, lists: true}, worker())
	if routed || !errors.Is(err, errNotYours) {
		t.Fatalf("routed=%t err=%v, want the refusal of worker", routed, err)
	}
	if got, routed, err := route(t, "@reviewer relis", false, access{locked: []string{"worker"}}, worker()); routed || err != nil {
		t.Fatalf("goes to %+v err=%v, want the message left to the parent", got, err)
	}
}

func TestARefusedMentionSpeaksTheLanguageOfItsReader(t *testing.T) {
	messages := clitext.NewMessages()
	ambiguous := &mention.AmbiguousError{Handle: "reviewer", Children: []string{"alpha", "beta"}}
	empty := &mention.EmptyError{Handle: "reviewer"}
	for _, refused := range []struct {
		err  error
		key  clitext.Key
		args clitext.Params
	}{
		{err: ambiguous, key: clitext.MentionAmbiguous, args: clitext.Params{clitext.ParamName: "reviewer", clitext.ParamSessions: `"alpha", "beta"`}},
		{err: empty, key: clitext.MentionEmpty, args: clitext.Params{clitext.ParamName: "reviewer"}},
	} {
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			want, err := messages.Text(lang, refused.key, refused.args)
			if err != nil {
				t.Fatal(err)
			}
			if got, translated := messages.ErrorText(lang, refused.err); !translated || got != want {
				t.Fatalf("%v reads %q, want %q", lang, got, want)
			}
		}
	}
	if got, want := ambiguous.Error(), `mention "reviewer" names several sessions: "alpha", "beta"`; got != want {
		t.Fatalf("log = %q, want %q", got, want)
	}
	if got, want := empty.Error(), `mention "reviewer" carries no message`; got != want {
		t.Fatalf("log = %q, want %q", got, want)
	}
}
