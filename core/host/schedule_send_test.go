//go:build !windows

package host

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/schedule/scheduler"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type storingOpener struct {
	store *state.State
}

func (o storingOpener) Create(ctx context.Context, spec gateway.CreateSession) (contracts.Result, error) {
	if opener := authz.PrincipalFrom(ctx).ID; opener != authz.LocalPrincipal {
		return contracts.Result{}, errors.New("the session is opened as " + opener + ", want the local operator")
	}
	return contracts.Result{}, o.store.AddSessionInSlot(state.Session{Name: spec.Name, Agent: spec.Agent, Person: authz.LocalPersonID}, nil)
}

type scheduledSend struct {
	recordRig

	schedules *scheduler.Scheduler
	answer    error
}

func newScheduledSend(t *testing.T, access connectors.Access) *scheduledSend {
	t.Helper()
	rig := &scheduledSend{recordRig: newRecordRig(t, access)}
	if err := rig.store.PutSchedule(schedule.Schedule{Name: "digest", Agent: "agent-a", Every: "30m", Task: "send the digest"}); err != nil {
		t.Fatal(err)
	}
	sendAsTheSession := func(session, _ string) bool {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		agent := asSession{disp: rig.hub, session: session, lang: rig.hub.languages.session(session), messages: clitext.NewMessages()}
		_, rig.answer = agent.Dispatch(ctx, []string{"record", "send", "mbox"})
		return true
	}
	rig.schedules = newHostScheduler(rig.store, storingOpener{store: rig.store}, sendAsTheSession, time.Now, time.Minute, slog.New(slog.DiscardHandler))
	return rig
}

func (r *scheduledSend) fire(t *testing.T) error {
	t.Helper()
	if err := r.schedules.Fire(t.Context(), "digest"); err != nil {
		t.Fatalf("Fire: %v", err)
	}
	return r.answer
}

func requireSendRefused(t *testing.T, err error, held connectors.Access) {
	t.Helper()
	denied, ok := errors.AsType[*connectors.AccessDeniedError](err)
	if !ok || denied.Need != connectors.AccessSend || denied.Held != held {
		t.Fatalf("scheduled send = %v, want the send access refused for the %s held", err, held)
	}
}

func TestAScheduledTaskSendsNothingWithoutTheSendGrant(t *testing.T) {
	for _, access := range []connectors.Access{connectors.AccessNone, connectors.AccessRead, connectors.AccessWrite} {
		t.Run(access.String(), func(t *testing.T) {
			rig := newScheduledSend(t, access)
			requireSendRefused(t, rig.fire(t), access)
			if rig.record.Sends() != 0 {
				t.Fatalf("sends = %d, want the send never to reach the plugin", rig.record.Sends())
			}
		})
	}
}

func TestAScheduledTaskSendsUnderTheSendGrantAndStopsOnceItIsTakenBack(t *testing.T) {
	rig := newScheduledSend(t, connectors.AccessSend)
	if err := rig.fire(t); err != nil {
		t.Fatalf("scheduled send under a send grant = %v, want it to run", err)
	}
	if rig.record.Sends() != 1 {
		t.Fatalf("sends = %d, want 1", rig.record.Sends())
	}
	if err := rig.catalog.Update(t.Context(), "mbox", func(instance *connectors.Instance) error {
		instance.Agents["agent-a"] = connectors.AccessWrite
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	requireSendRefused(t, rig.fire(t), connectors.AccessWrite)
	if rig.record.Sends() != 1 {
		t.Fatalf("sends = %d, want the grant taken back to stop the next send", rig.record.Sends())
	}
}
