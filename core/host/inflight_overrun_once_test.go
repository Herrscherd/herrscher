package host

import (
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func TestHubTeardownOverrunIsAnnouncedOncePerStop(t *testing.T) {
	warnings := &warntest.Buffer{}
	h := newInflightHub(t, "overrun-"+turn.NewID(), time.Minute, warnings)

	h.warnHubOverrun()
	h.warnHubOverrun()

	if got := strings.Count(warnings.String(), hubOverrunText(h, "")); got != 1 {
		t.Fatalf("the hub teardown overrun was announced %d times, want exactly once: %q", got, warnings.String())
	}
}

func TestOperatorCommandOverrunIsNotAHubTeardownOverrun(t *testing.T) {
	warnings := &warntest.Buffer{}
	h := newInflightHub(t, "operator-"+turn.NewID(), 200*time.Millisecond, warnings)

	h.warnCommandHandlerOverrun(h.teardownGrace)

	if strings.Contains(warnings.String(), hubOverrunText(h, "")) {
		t.Fatalf("a stuck operator command announced the hub teardown: %q", warnings.String())
	}
	if got := strings.Count(warnings.String(), commandOverrunText(h, h.teardownGrace)); got != 1 {
		t.Fatalf("the stuck command was announced %d times, want exactly once: %q", got, warnings.String())
	}
}
