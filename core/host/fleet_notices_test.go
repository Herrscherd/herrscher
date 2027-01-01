package host

import (
	"context"
	"io"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/noticefeed"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/sshtest"
)

type recordedNotice struct {
	contracts.Notice

	session string
}

func recordedNotices() (*noticefeed.Feed, *[]recordedNotice) {
	var got []recordedNotice
	notices := noticesHeardBy(func(session string, event contracts.Event) {
		if eventview.Of(event).Notice != nil {
			got = append(got, recordedNotice{Notice: *eventview.Of(event).Notice, session: session})
		}
	})
	return notices, &got
}

func requireFleetNotices(t *testing.T, got []recordedNotice) {
	t.Helper()
	for _, notice := range got {
		if notice.session != "" {
			t.Fatalf("notice %v session = %q, want a fleet notice without a session", notice.Code, notice.session)
		}
	}
}

func TestAHostThatDropsIsANoticeOfTheWholeFleet(t *testing.T) {
	sshtest.Install(t, "exit 255")
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	up, seen := true, time.Now()
	if err := store.AddHost(pinnedForTest(fleet.Host{Name: "alpha", SSH: "me@alpha", Reachable: &up, ReachableAt: &seen})); err != nil {
		t.Fatal(err)
	}
	notices, got := recordedNotices()

	newHostWatch(store, testHostDialer(testRuntime(t)), notices).Round(t.Context())

	if len(*got) != 1 {
		t.Fatalf("host notices = %+v, want one", *got)
	}
	requireFleetNotices(t, *got)
	if notice := (*got)[0]; notice.Code != contracts.CodeHostOffline || len(notice.Args) != 1 || notice.Args[0].Name() != "Host" {
		t.Fatalf("notice = %+v, want the host that dropped", notice)
	}
}

type heldMemory struct {
	mem memory.Memory
}

func (h heldMemory) Borrow(context.Context) (memory.Memory, io.Closer, error) {
	return h.mem, io.NopCloser(nil), nil
}

func (heldMemory) Explain(cause error) error { return cause }

type stoppableWatch struct{ done *atomic.Bool }

func (w stoppableWatch) Run(ctx context.Context) {
	<-ctx.Done()
	w.done.Store(true)
}

func TestFleetWatchesAreJoinedWhenStopped(t *testing.T) {
	var done atomic.Bool
	stop := startFleetWatches(t.Context(), stoppableWatch{done: &done})

	stop()

	if !done.Load() {
		t.Fatal("stop returned before the fleet watch exited")
	}
}
