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
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func TestSessionFailureNoticeCarriesTheCodeAndTheCause(t *testing.T) {
	h := testHub(t, &hub{st: &state.State{}, messages: clitext.NewMessages(), warnings: io.Discard, lang: i18n.English})
	var published []contracts.Event
	h.eventPublisher = func(_ string, event contracts.Event) {
		published = append(published, event)
	}
	h.reportSessionFailure(state.Session{Person: authz.LocalPersonID, Name: "revue"}, supervisor.StagePrepare, errors.New("boom"))
	if len(published) != 1 || published[0].Notice == nil {
		t.Fatalf("published = %+v, want one notice", published)
	}
	notice := *published[0].Notice
	if notice.Code != contracts.CodeSessionPrepareFailed {
		t.Fatalf("code = %v, want the prepare failure", notice.Code.Key())
	}
	text := renderNoticeIn(t, i18n.English, notice)
	if !strings.Contains(text, "revue") || !strings.Contains(text, "boom") {
		t.Fatalf("rendered %q, want the session name and the cause", text)
	}
}

func TestSessionFailureWithoutAnEventSinkIsLogged(t *testing.T) {
	logged := warntest.CaptureDefaultLog(t)

	h := testHub(t, &hub{st: &state.State{}, messages: clitext.NewMessages(), warnings: io.Discard, lang: i18n.English})
	h.reportSessionFailure(state.Session{Person: authz.LocalPersonID, Name: "revue"}, supervisor.StageLaunch, errors.New("boom"))
	awaitLogged(t, logged, "session failure not published")

	if !strings.Contains(logged.String(), "revue") {
		t.Fatalf("a failure with no sink must be logged, got %q", logged.String())
	}
}
