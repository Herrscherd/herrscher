package uicmd

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/ui"
)

func TestAnAppIsKeptListedReadAndDeleted(t *testing.T) {
	built := newRig(t)
	if got := built.answer(t, nil, groupApps, verbList); got != "[]" {
		t.Fatalf("list before any set = %s, want an empty array", got)
	}
	revision := ui.Content(chessBoard).Revision()
	if got := built.answer(t, map[string]string{paramAppID: "chess", paramApp: chessBoard}, groupApps, verbSet); got != revision {
		t.Fatalf("set = %q, want the revision %s", got, revision)
	}
	if got, want := built.answer(t, nil, groupApps, verbList), `[{"id":"chess","revision":"`+revision+`","served":true}]`; got != want {
		t.Fatalf("list = %s, want %s", got, want)
	}
	if got, want := built.answer(t, map[string]string{paramAppID: "chess"}, groupApps, verbGet), `{"revision":"`+revision+`","app":`+chessBoard+`}`; got != want {
		t.Fatalf("get = %s, want %s", got, want)
	}
	if _, err := built.run(t, map[string]string{paramAppID: "chess", paramIfRevision: "stale"}, groupApps, verbDelete); !errors.Is(err, ui.ErrAppStale) {
		t.Fatalf("delete with a stale revision = %v, want %v", err, ui.ErrAppStale)
	}
	built.answer(t, map[string]string{paramAppID: "chess", paramIfRevision: revision}, groupApps, verbDelete)
	if got := built.answer(t, nil, groupApps, verbList); got != "[]" {
		t.Fatalf("list after delete = %s, want an empty array", got)
	}
}

func TestAnAppReadsOnlyTheCommandsOpenToEveryInterface(t *testing.T) {
	document := `{"declaration":{"widgets":[{"id":"chess.board","title":"chess.board.title","root":{"type":"markdown","text":"chess.board.title","bind":{"verb":["album","count"]}}}]},"catalog":{"en":[{"id":"chess.board.title","other":"Board"}]}}`
	if _, err := newRig(t).run(t, map[string]string{paramAppID: "chess", paramApp: document}, groupApps, verbSet); !errors.Is(err, ui.ErrAppInvalid) {
		t.Fatalf("an app bound to the command of a plugin = %v, want %v", err, ui.ErrAppInvalid)
	}
}
