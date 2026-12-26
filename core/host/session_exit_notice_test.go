package host

import (
	"errors"
	"io"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func TestSessionBridgeExitIsPublishedAsUnexpectedWithTheCause(t *testing.T) {
	h := testHub(t, &hub{st: &state.State{}, messages: clitext.NewMessages(), warnings: io.Discard, lang: i18n.English})
	var published []contracts.Event
	h.eventPublisher = func(_ string, event contracts.Event) {
		published = append(published, event)
	}
	h.reportSessionFailure(state.Session{Person: authz.LocalPersonID, Name: "revue"}, supervisor.StageExited, errors.New("signal: killed"))
	if len(published) != 1 || published[0].Notice == nil {
		t.Fatalf("published = %+v, want one notice", published)
	}
	notice := *published[0].Notice
	if notice.Code != contracts.CodeUnexpected {
		t.Fatalf("code = %v, want the unexpected code, which carries the rendered text", notice.Code.Key())
	}
	text := renderNoticeIn(t, i18n.English, notice)
	if !strings.Contains(text, "revue") || !strings.Contains(text, "signal: killed") || !strings.Contains(text, "restarts") {
		t.Fatalf("rendered %q, want the session name, the cause and the restart", text)
	}
}
