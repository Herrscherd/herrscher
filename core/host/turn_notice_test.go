package host

import (
	"encoding/json"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func interruptedTurnTranscript(t *testing.T) string {
	t.Helper()
	partDir := t.TempDir()
	h, _ := newMarkHub(t, partDir, state.Session{Person: authz.LocalPersonID, Name: "main", InterruptedTurn: "turn-1"})
	if err := transcripts.Append(discardLogger(), transcripts.Path(partDir, "main"), transcripts.Entry{Role: "user", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	h.announceInterruptedTurn(state.Session{Person: authz.LocalPersonID, Name: "main", InterruptedTurn: "turn-1"})
	return partDir
}

func TestInterruptedTurnScrollbackLineCarriesTheNotice(t *testing.T) {
	partDir := interruptedTurnTranscript(t)
	h := testHub(t, &hub{messages: clitext.NewMessages(), partDir: partDir})

	lines := h.Scrollback("main")
	if len(lines) != 2 {
		t.Fatalf("scrollback = %+v, want the user line and the interruption", lines)
	}
	if lines[0].Notice != nil || lines[0].Text != "hi" {
		t.Fatalf("user line = %+v, want text hi and no notice", lines[0])
	}
	interrupted := lines[1]
	if interrupted.Notice == nil || interrupted.Notice.Code != contracts.CodeTurnInterrupted || interrupted.Notice.Args != nil {
		t.Fatalf("interruption notice = %+v, want CodeTurnInterrupted without arguments", interrupted.Notice)
	}
	if interrupted.Text != "" {
		t.Fatalf("interruption text = %q, want none: the TUI renders the notice from its code", interrupted.Text)
	}
	if interrupted.TurnID != "turn-1" {
		t.Fatalf("interruption TurnID = %q, want the interrupted turn turn-1", interrupted.TurnID)
	}
}

func TestAnnounceInterruptedTurnDoesNotDuplicateAnAnnouncedNotice(t *testing.T) {
	partDir := t.TempDir()
	h, st := newMarkHub(t, partDir, state.Session{Person: authz.LocalPersonID, Name: "main", InterruptedTurn: "turn-1"})
	if err := transcripts.Append(discardLogger(), transcripts.Path(partDir, "main"), transcripts.Entry{Role: "notice", Kind: turnInterruptedKind, TurnID: "turn-1"}); err != nil {
		t.Fatal(err)
	}

	h.announceInterruptedTurn(state.Session{Person: authz.LocalPersonID, Name: "main", InterruptedTurn: "turn-1"})

	var notices int
	lines := h.Scrollback("main")
	for i := range lines {
		if lines[i].Notice != nil {
			notices++
		}
	}
	if notices != 1 {
		t.Fatalf("scrollback = %+v after a restart, want the single notice already written for turn-1", lines)
	}
	if got, _ := st.FindSession("main"); got.InterruptedTurn != "" {
		t.Fatalf("mark = %q after a restart that found the notice, want cleared", got.InterruptedTurn)
	}
}

func TestSessionScrollbackJSONKeepsTheNotice(t *testing.T) {
	partDir := interruptedTurnTranscript(t)

	ctx := clitext.WithCallerLanguage(t.Context(), i18n.French.String())
	englishFallback := func() i18n.Language { return i18n.English }
	reg := mountSessionReads(t, sessionReadSource{partDir: partDir, lang: englishFallback})
	result, err := reg.Dispatch(ctx, []string{nsSession, "scrollback", "--name", "main"})
	if err != nil {
		t.Fatalf("session scrollback: %v", err)
	}
	raw, ok := renderedOK(result, true)
	if !ok {
		t.Fatalf("session scrollback data = %T, want a JSON string", result.Data())
	}
	var lines []contracts.ScrollbackLine
	if err = json.Unmarshal([]byte(raw), &lines); err != nil {
		t.Fatalf("session scrollback JSON: %v", err)
	}
	if len(lines) != 2 || lines[1].Notice == nil || lines[1].Notice.Code != contracts.CodeTurnInterrupted {
		t.Fatalf("session scrollback = %s, want the interruption line to keep CodeTurnInterrupted", raw)
	}
	if strings.Count(raw, `"Notice"`) != 1 {
		t.Fatalf("session scrollback = %s, want a notice only on the interruption line", raw)
	}
	want, err := contracts.NewRenderer().Render(i18n.French, contracts.Notice{Code: contracts.CodeTurnInterrupted})
	if err != nil {
		t.Fatalf("contracts render: %v", err)
	}
	if lines[1].Text != want {
		t.Fatalf("session scrollback text = %q, want the interruption in the client language %q", lines[1].Text, want)
	}
}
