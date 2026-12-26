package coordination

import (
	"context"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
)

func sendersInto(senders *[]backlog.Handoff) seeding {
	return func(_, _ string, handoff backlog.Handoff) bool {
		*senders = append(*senders, handoff)
		return true
	}
}

func TestEveryWorkerReceivesTheBriefOfItsLead(t *testing.T) {
	brief := backlog.Handoff{Delegated: true, Exchange: exchange.Exchange{From: "lead", Genre: exchange.Brief}}
	cases := []struct {
		name  string
		spawn func(ctx context.Context, c *Coordinator, role string) error
		want  []backlog.Handoff
	}{
		{
			name: "delegate",
			spawn: func(ctx context.Context, c *Coordinator, role string) error {
				_, err := c.Delegate(ctx, contracts.DelegateRequest{FromSession: "lead", ToAgent: "scripter", Role: role, Task: "écris"})
				return err
			},
			want: []backlog.Handoff{brief},
		},
		{
			name: "fanout",
			spawn: func(ctx context.Context, c *Coordinator, role string) error {
				_, err := c.FanOut(ctx, contracts.FanOutRequest{FromSession: "lead", ToAgent: "scripter", Role: role, Tasks: []string{"t1", "t2"}})
				return err
			},
			want: []backlog.Handoff{brief, brief},
		},
		{
			name: "route",
			spawn: func(ctx context.Context, c *Coordinator, role string) error {
				_, _, err := c.Route(ctx, contracts.RouteRequest{FromSession: "lead", Role: role, Task: "un module lua"})
				return err
			},
			want: []backlog.Handoff{brief},
		},
	}
	for _, tc := range cases {
		for _, role := range []string{"", "research"} {
			t.Run(tc.name+"/"+role, func(t *testing.T) {
				var senders []backlog.Handoff
				scripter := Agent{Name: "scripter", Tags: []string{"lua"}, Roles: map[string]string{"research": "gum-mini"}}
				c := routeCoordinator(&fakeCreator{}, []Agent{scripter}, Session{Name: "lead", Project: "proj", Worktree: "/wt/lead", Vendor: "banyan"}, nil)
				c.Inbox = &fakeInbox{seed: sendersInto(&senders)}

				if err := tc.spawn(t.Context(), c, role); err != nil {
					t.Fatalf("%s: %v", tc.name, err)
				}
				if !slices.Equal(senders, tc.want) {
					t.Fatalf("%s senders = %+v, want %+v", tc.name, senders, tc.want)
				}
			})
		}
	}
}

func TestAHandedOverSessionReceivesItsTaskFromNoLead(t *testing.T) {
	var senders []backlog.Handoff
	c := newCoordinator(&fakeCreator{}, fakeAgents{known: map[string]bool{"scripter": true}}, &fakeWorktrees{clean: true},
		fakeSessions{list: []Session{{Name: "alpha", Worktree: "/wt/alpha"}}}, &fakeCloser{}, sendersInto(&senders))

	if _, err := c.Handoff(t.Context(), contracts.HandoffRequest{FromSession: "alpha", ToAgent: "scripter", Task: "finir"}); err != nil {
		t.Fatalf("handoff: %v", err)
	}
	if !slices.Equal(senders, []backlog.Handoff{{}}) {
		t.Fatalf("handoff senders = %+v, want one without a lead", senders)
	}
}

func TestAReportAndAMergeAreToldInTheNameOfTheirWorker(t *testing.T) {
	var senders []backlog.Handoff
	c := newCoordinator(&fakeCreator{}, fakeAgents{}, &fakeWorktrees{clean: true, merge: MergeConflict, mergeConf: []string{"a.txt"}},
		fakeSessions{list: []Session{{Name: "lead", Worktree: "/wt/lead"}, {Name: "worker", Worktree: "/wt/worker", Parent: "lead"}}}, &fakeCloser{}, sendersInto(&senders))

	if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: "worker", Summary: "ok"}); err != nil {
		t.Fatalf("report: %v", err)
	}
	if _, err := c.Merge(t.Context(), contracts.MergeRequest{FromSession: "lead", Worker: "worker"}); err != nil {
		t.Fatalf("merge: %v", err)
	}
	want := []backlog.Handoff{
		{Exchange: exchange.Exchange{From: "worker", Genre: exchange.Report}},
		{Exchange: exchange.Exchange{From: "worker", Genre: exchange.Merge}},
	}
	if !slices.Equal(senders, want) {
		t.Fatalf("senders = %+v, want %+v", senders, want)
	}
}
