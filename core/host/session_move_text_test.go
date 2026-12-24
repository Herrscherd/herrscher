package host

import (
	"context"
	"errors"
	"io/fs"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
)

func TestStartMovedReportsAMissingSessionAsATypedError(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	if _, err := f.st.RemoveSession("alpha"); err != nil {
		t.Fatal(err)
	}
	err := f.deps.startMoved(t.Context(), "alpha", true)
	if _, found := errors.AsType[*NotFoundError](err); !found {
		t.Fatalf("err = %v, want a *NotFoundError for the session that vanished", err)
	}
	if len(f.restart) != 0 {
		t.Fatalf("restarts = %v, nothing may restart a session that is not there", f.restart)
	}
}

func TestMoveStoppedAtAStepIsWrittenInFrench(t *testing.T) {
	err := &moveStoppedError{stage: &sessionmove.StageError{Stage: sessionmove.StageReceive, Err: sessionmove.ErrBundleInvalid}}
	french := localizeHostError(clitext.NewMessages(), clitext.NewMessages(), i18n.French, err)
	want := "le déplacement de session s'est arrêté à l'étape réception et la session reste sur son hôte d'origine : le bundle ne se vérifie pas"
	if french.Error() != want {
		t.Fatalf("french = %q, want %q", french.Error(), want)
	}
	if !errors.Is(french, errMoveFailed) || !errors.Is(french, sessionmove.ErrBundleInvalid) {
		t.Fatal("the localized error lost its sentinels")
	}
	english := localizeHostError(clitext.NewMessages(), clitext.NewMessages(), i18n.English, err)
	if english.Error() != err.Error() {
		t.Fatalf("english = %q, want %q", english.Error(), err.Error())
	}
}

func TestMoveStateErrorIsWrittenInFrench(t *testing.T) {
	cause := errors.New("boom")
	err := &moveStateError{cause: cause}
	french := localizeHostError(clitext.NewMessages(), clitext.NewMessages(), i18n.French, err)
	want := "la session reste enregistrée sur la destination et son origine est intacte, mais le démon n'a pas pu noter le retour sur l'origine : réparez l'entrée de la session à la main : boom"
	if french.Error() != want {
		t.Fatalf("french = %q, want %q", french.Error(), want)
	}
	if !errors.Is(french, sessionmove.ErrStateAtDestination) || !errors.Is(french, cause) {
		t.Fatal("the localized error lost its sentinel or its cause")
	}
}

func TestMoveStoppedOnAnUnreadableTranscriptIsWrittenInFrench(t *testing.T) {
	cause := &sessionmove.TranscriptError{Cause: &fs.PathError{Op: "open", Path: "/home/u/.banyan/projects/x/tok.jsonl", Err: fs.ErrNotExist}}
	err := &moveStoppedError{stage: &sessionmove.StageError{Stage: sessionmove.StageTranscript, Err: cause}}
	french := localizeHostError(clitext.NewMessages(), clitext.NewMessages(), i18n.French, err)
	want := "le déplacement de session s'est arrêté à l'étape transcription et la session reste sur son hôte d'origine : la transcription de la conversation de la session est illisible sur son hôte d'origine"
	if french.Error() != want {
		t.Fatalf("french = %q, want %q", french.Error(), want)
	}
	if !errors.Is(french, sessionmove.ErrTranscriptUnreadable) || !errors.Is(french, fs.ErrNotExist) {
		t.Fatal("the localized error lost its sentinel or its cause")
	}
}

func TestMoveDestinationAtAnotherPathIsWrittenInFrench(t *testing.T) {
	err := createAt(t.Context(), "/srv/want", func(context.Context) (string, error) { return "/srv/got", nil })
	if _, found := errors.AsType[*moveDestinationDirError](err); !found {
		t.Fatalf("err = %v, want a *moveDestinationDirError", err)
	}
	french := localizeHostError(clitext.NewMessages(), clitext.NewMessages(), i18n.French, err)
	want := "la destination a créé le worktree à /srv/got au lieu de /srv/want, où le déplacement l'attend"
	if french.Error() != want {
		t.Fatalf("french = %q, want %q", french.Error(), want)
	}
	english := "the destination created the worktree at /srv/got instead of /srv/want, where the move expects it"
	if err.Error() != english {
		t.Fatalf("english = %q, want %q", err.Error(), english)
	}
}
