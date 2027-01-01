package sessionpresence

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/gateway"
)

const (
	agentRin   = "rin"
	gatewayDis = "chat"
	textSet    = "#dev"
	textShown  = "#dev · Refonte"
	testWait   = time.Minute
)

var errPlatform = errors.New("platform unreachable")

type fixture struct {
	voices  []Voice
	errs    []error
	calls   []string
	clock   time.Time
	logs    bytes.Buffer
	watch   *Watch
	waiting []bool
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{clock: time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)}
	f.watch = New(Needs{
		Followed: func() []Voice { return f.voices },
		Refresh: func(ctx context.Context, agentName, kind string) error {
			_, bounded := ctx.Deadline()
			f.waiting = append(f.waiting, bounded)
			f.calls = append(f.calls, agentName+"/"+kind)
			if len(f.errs) == 0 {
				return nil
			}
			err := f.errs[0]
			f.errs = f.errs[1:]
			return err
		},
		Now:  func() time.Time { return f.clock },
		Wait: testWait,
		Log:  slog.New(slog.NewTextHandler(&f.logs, nil)),
	})
	return f
}

func (f *fixture) show(text string) {
	f.voices = []Voice{{Agent: agentRin, Kind: gatewayDis, Text: text}}
}

func TestFirstPassTransmitsTheCurrentText(t *testing.T) {
	f := newFixture(t)
	f.show(textShown)
	f.watch.Round(t.Context())
	if !slices.Equal(f.calls, []string{"rin/chat"}) {
		t.Fatalf("first pass refreshed %v", f.calls)
	}
}

func TestUnchangedTextIsNotRefreshedAgain(t *testing.T) {
	f := newFixture(t)
	f.show(textShown)
	f.watch.Round(t.Context())
	f.watch.Round(t.Context())
	f.watch.Round(t.Context())
	if len(f.calls) != 1 {
		t.Fatalf("refreshed %d times for one text", len(f.calls))
	}
}

func TestChangedTextRefreshesOnce(t *testing.T) {
	f := newFixture(t)
	f.show(textSet)
	f.watch.Round(t.Context())
	f.show(textShown)
	f.watch.Round(t.Context())
	f.watch.Round(t.Context())
	if len(f.calls) != 2 {
		t.Fatalf("refreshed %d times, want 2", len(f.calls))
	}
}

func TestClosedSessionRestoresTheSetText(t *testing.T) {
	f := newFixture(t)
	f.show(textShown)
	f.watch.Round(t.Context())
	f.show(textSet)
	f.watch.Round(t.Context())
	if len(f.calls) != 2 {
		t.Fatalf("closing the session refreshed %d times, want 2", len(f.calls))
	}
}

func TestFailedRefreshRetriesAtMostOncePerMinute(t *testing.T) {
	f := newFixture(t)
	f.errs = []error{errPlatform, errPlatform}
	f.show(textShown)
	f.watch.Round(t.Context())
	f.watch.Round(t.Context())
	if len(f.calls) != 1 {
		t.Fatalf("retried within the minute: calls %v", f.calls)
	}
	f.clock = f.clock.Add(time.Minute)
	f.watch.Round(t.Context())
	if len(f.calls) != 2 {
		t.Fatalf("no retry after a minute: calls %v", f.calls)
	}
	if lines := strings.Count(f.logs.String(), "bot presence not refreshed"); lines != 1 {
		t.Fatalf("failure logged %d times, want once per failure", lines)
	}
}

func TestAFailedFirstPassWithAnEmptyTextIsRetried(t *testing.T) {
	f := newFixture(t)
	f.errs = []error{errPlatform}
	f.show("")
	f.watch.Round(t.Context())
	f.clock = f.clock.Add(time.Minute)
	f.watch.Round(t.Context())
	if len(f.calls) != 2 {
		t.Fatalf("an empty text that failed was not sent again: calls %v", f.calls)
	}
}

func TestTheFormerTextIsSentAgainAfterAFailedChange(t *testing.T) {
	f := newFixture(t)
	f.show(textSet)
	f.watch.Round(t.Context())
	f.errs = []error{errPlatform}
	f.show(textShown)
	f.watch.Round(t.Context())
	f.show(textSet)
	f.clock = f.clock.Add(time.Minute)
	f.watch.Round(t.Context())
	if len(f.calls) != 3 {
		t.Fatalf("the former text was not sent after a change that may have applied: calls %v", f.calls)
	}
}

func TestRecoveredRefreshStopsRetrying(t *testing.T) {
	f := newFixture(t)
	f.errs = []error{errPlatform}
	f.show(textShown)
	f.watch.Round(t.Context())
	f.clock = f.clock.Add(time.Minute)
	f.watch.Round(t.Context())
	f.clock = f.clock.Add(time.Hour)
	f.watch.Round(t.Context())
	if len(f.calls) != 2 {
		t.Fatalf("calls after recovery %v", f.calls)
	}
}

func TestNoOwnBotIsNotRetriedBeforeATextChange(t *testing.T) {
	f := newFixture(t)
	f.errs = []error{gateway.ErrNoOwnBot}
	f.show(textShown)
	f.watch.Round(t.Context())
	f.clock = f.clock.Add(time.Hour)
	f.watch.Round(t.Context())
	if len(f.calls) != 1 {
		t.Fatalf("retried without a change: calls %v", f.calls)
	}
	f.show(textSet)
	f.watch.Round(t.Context())
	if len(f.calls) != 2 {
		t.Fatalf("a changed text was not sent: calls %v", f.calls)
	}
}

func TestVoiceNoLongerFollowedIsForgotten(t *testing.T) {
	f := newFixture(t)
	f.show(textShown)
	f.watch.Round(t.Context())
	f.voices = nil
	f.watch.Round(t.Context())
	f.show(textShown)
	f.watch.Round(t.Context())
	if len(f.calls) != 2 {
		t.Fatalf("a voice back after a pause was not sent again: calls %v", f.calls)
	}
}

func TestRefreshIsBoundedByTheWait(t *testing.T) {
	f := newFixture(t)
	f.show(textShown)
	f.watch.Round(t.Context())
	if len(f.waiting) != 1 || !f.waiting[0] {
		t.Fatalf("refresh without a deadline: %v", f.waiting)
	}
}

func TestCancelledContextStopsThePass(t *testing.T) {
	f := newFixture(t)
	f.voices = []Voice{{Agent: agentRin, Kind: gatewayDis, Text: textShown}, {Agent: "sam", Kind: gatewayDis, Text: textShown}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	f.watch.Round(ctx)
	if len(f.calls) != 0 {
		t.Fatalf("a cancelled pass refreshed %v", f.calls)
	}
}
