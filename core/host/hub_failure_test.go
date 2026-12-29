package host

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/framestest"
)

func TestSessionFailureNoticeCarriesTheCodeAndTheCause(t *testing.T) {
	h := testHub(t, hubNeeds{languages: spokenLanguages{fallback: fixedLanguageSource(i18n.English)}})
	var published []contracts.Event
	h.sessions.notices = noticesHeardBy(func(_ string, event contracts.Event) {
		published = append(published, event)
	})
	failuresOf(h).report(supervisor.Session{Name: "revue"}, supervisor.StagePrepare, errors.New("boom"))
	if len(published) != 1 || eventview.Of(published[0]).Notice == nil {
		t.Fatalf("published = %+v, want one notice", published)
	}
	notice := *eventview.Of(published[0]).Notice
	if notice.Code != contracts.CodeSessionPrepareFailed {
		t.Fatalf("code = %v, want the prepare failure", notice.Code.Key())
	}
	text := renderNoticeIn(t, i18n.English, notice)
	if !strings.Contains(text, "revue") || !strings.Contains(text, "boom") {
		t.Fatalf("rendered %q, want the session name and the cause", text)
	}
}

func TestASessionFailureBeforeTheSocketsOpenIsKeptByTheJournal(t *testing.T) {
	h := testHub(t, hubNeeds{languages: spokenLanguages{fallback: fixedLanguageSource(i18n.English)}})
	failuresOf(h).report(supervisor.Session{Name: "revue"}, supervisor.StageLaunch, errors.New("boom"))

	journal := h.sessions.journal
	kept := journal.CatchUp(protocol.EventCursor{Session: "revue"}, journal.Current())
	if len(kept) == 0 || eventview.Of(kept[0].Event).Notice == nil || eventview.Of(kept[0].Event).Notice.Code != contracts.CodeSessionLaunchFailed {
		t.Fatalf("kept %v, want the failure of the session", framestest.Texts(kept))
	}
}
