package audit_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/devicelink"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/devices/audit"
	"github.com/Herrscherd/herrscher/core/internal/metrics"
)

var errRolesUnreadable = errors.New("the role table cannot be read")

type trace struct {
	records []audit.Record
	counts  *metrics.Registry
	now     time.Time
}

func (tr *trace) journal(path []string, roleErr error) *audit.Journal {
	return audit.New(audit.Needs{
		Now:     func() time.Time { return tr.now },
		Holder:  func(authz.Principal) (authz.Holder, error) { return authz.Holder{}, roleErr },
		Resolve: func([]string) []string { return path },
		Judge: func(err error) audit.Outcome {
			if err != nil {
				return audit.RefusedByRole
			}
			return audit.Accepted
		},
		Metrics: tr.counts,
		Export:  func(_ context.Context, record audit.Record) { tr.records = append(tr.records, record) },
	})
}

func newTrace() *trace {
	return &trace{counts: metrics.NewRegistry(), now: time.Unix(1000, 0)}
}

func (tr *trace) requireOne(t *testing.T, want audit.Record) {
	t.Helper()
	if len(tr.records) != 1 || tr.records[0] != want {
		t.Fatalf("exported %+v, want only %+v", tr.records, want)
	}
	counts := tr.counts.Snapshot().DeviceCommands
	if len(counts) != 1 || counts[0].Outcome != string(want.Outcome) || counts[0].Role != want.Role || counts[0].Count != 1 {
		t.Fatalf("device command counts = %+v, want one %s", counts, want.Outcome)
	}
}

func TestACommandIsTracedWithItsPathItsOutcomeAndItsDuration(t *testing.T) {
	const took = 2 * time.Second
	tr := newTrace()
	started := tr.now
	journal := tr.journal([]string{"device", "list", "deep"}, nil)
	call, err := journal.Begin(devicelink.Identity{Route: devices.RouteLocal}, []string{"device", "list"})
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	tr.now = started.Add(took)
	journal.End(t.Context(), call, nil)
	tr.requireOne(t, audit.Record{
		Role: authz.Holder{}.String(), Route: devices.RouteLocal, Verb: "device", Subverb: "list",
		Outcome: audit.Accepted, Started: started, Ended: started.Add(took),
	})
}

func TestACommandWhoseRoleCannotBeReadIsStillTraced(t *testing.T) {
	tr := newTrace()
	journal := tr.journal(nil, errRolesUnreadable)
	call, err := journal.Begin(devicelink.Identity{Route: devices.RouteTailnet}, []string{"nosuchverb"})
	if !errors.Is(err, errRolesUnreadable) {
		t.Fatalf("Begin = %v, want the unreadable role table", err)
	}
	journal.End(t.Context(), call, err)
	tr.requireOne(t, audit.Record{
		Role: authz.Holder{}.String(), Route: devices.RouteTailnet, Verb: audit.UnknownVerb,
		Outcome: audit.RefusedByRole, Started: tr.now, Ended: tr.now,
	})
}

func TestAMalformedRequestIsTracedAsAnError(t *testing.T) {
	tr := newTrace()
	tr.journal(nil, errRolesUnreadable).Malformed(t.Context(), devicelink.Identity{Route: devices.RouteLocal})
	tr.requireOne(t, audit.Record{
		Role: authz.Holder{}.String(), Route: devices.RouteLocal, Verb: audit.UnknownVerb,
		Outcome: audit.Errored, Started: tr.now, Ended: tr.now,
	})
}
