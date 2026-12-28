package host

import (
	"context"
	"errors"
	"io/fs"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
)

func TestMoveStoppedAtAStepIsWrittenInFrench(t *testing.T) {
	err := &relocation.StoppedError{Stage: &sessionmove.StageError{Stage: sessionmove.StageReceive, Err: sessionmove.ErrBundleInvalid}}
	french := errortext.Localize(clitext.NewMessages(), i18n.French, err)
	want := "le déplacement de session s'est arrêté à l'étape réception et la session reste sur son hôte d'origine : le bundle ne se vérifie pas"
	if french.Error() != want {
		t.Fatalf("french = %q, want %q", french.Error(), want)
	}
	if !errors.Is(french, relocation.ErrFailed) || !errors.Is(french, sessionmove.ErrBundleInvalid) {
		t.Fatal("the localized error lost its sentinels")
	}
	english := errortext.Localize(clitext.NewMessages(), i18n.English, err)
	if english.Error() != err.Error() {
		t.Fatalf("english = %q, want %q", english.Error(), err.Error())
	}
}

func TestMoveStateErrorIsWrittenInFrench(t *testing.T) {
	cause := errors.New("boom")
	err := &relocation.LeftAtDestinationError{Cause: cause}
	french := errortext.Localize(clitext.NewMessages(), i18n.French, err)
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
	err := &relocation.StoppedError{Stage: &sessionmove.StageError{Stage: sessionmove.StageTranscript, Err: cause}}
	french := errortext.Localize(clitext.NewMessages(), i18n.French, err)
	want := "le déplacement de session s'est arrêté à l'étape transcription et la session reste sur son hôte d'origine : la transcription de la conversation de la session est illisible sur son hôte d'origine"
	if french.Error() != want {
		t.Fatalf("french = %q, want %q", french.Error(), want)
	}
	if !errors.Is(french, sessionmove.ErrTranscriptUnreadable) || !errors.Is(french, fs.ErrNotExist) {
		t.Fatal("the localized error lost its sentinel or its cause")
	}
}

func TestMoveDestinationAtAnotherPathIsWrittenInFrench(t *testing.T) {
	err := relocation.CreateAt(t.Context(), "/srv/want", func(context.Context) (string, error) { return "/srv/got", nil })
	if _, found := errors.AsType[*relocation.OtherPathError](err); !found {
		t.Fatalf("err = %v, want a *relocation.OtherPathError", err)
	}
	french := errortext.Localize(clitext.NewMessages(), i18n.French, err)
	want := "la destination a créé le worktree à /srv/got au lieu de /srv/want, où le déplacement l'attend"
	if french.Error() != want {
		t.Fatalf("french = %q, want %q", french.Error(), want)
	}
	english := "the destination created the worktree at /srv/got instead of /srv/want, where the move expects it"
	if err.Error() != english {
		t.Fatalf("english = %q, want %q", err.Error(), english)
	}
}
