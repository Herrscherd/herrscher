package coordination

import (
	"fmt"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestCoordinationViewProjectsJoinState(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
			{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
			{Name: "w3", Worktree: "/wt/w3", Parent: "lead"},
		}, &seeded)

	if _, err := c.Seal(t.Context(), contracts.SealRequest{FromSession: "lead", Expected: 3}); err != nil {
		t.Fatalf("seal: %v", err)
	}
	for _, w := range []string{"w1", "w2"} {
		if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: w, Summary: "ok"}); err != nil {
			t.Fatalf("report %s: %v", w, err)
		}
	}

	got, ok := c.View("lead")
	if !ok {
		t.Fatal("lead should have a coordination view")
	}
	if got.Role != "lead" || got.Lead != "lead" || got.Reported != 2 || got.Expected != 3 || got.Complete {
		t.Fatalf("got %+v, want lead reported=2 expected=3 complete=false", got)
	}

	if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: "w3", Summary: "ok"}); err != nil {
		t.Fatalf("report w3: %v", err)
	}
	got, _ = c.View("lead")
	if got.Reported != 3 || !got.Complete {
		t.Fatalf("after last report got %+v, want reported=3 complete=true", got)
	}

	wv, ok := c.View("w1")
	if !ok || wv.Role != "worker" || wv.Lead != "lead" {
		t.Fatalf("worker view = %+v ok=%v, want worker lead=lead", wv, ok)
	}

	if _, ok := c.View("nope"); ok {
		t.Fatal("unknown session should have no view")
	}
}

func TestCoordinationViewConcurrentWithReport(t *testing.T) {
	var seeded []string
	workers := []Session{{Name: "lead", Worktree: "/wt/lead"}}
	names := make([]string, 0, 32)
	for i := range 32 {
		n := fmt.Sprintf("w%d", i)
		names = append(names, n)
		workers = append(workers, Session{Name: n, Worktree: "/wt/" + n, Parent: "lead"})
	}
	c := newTestCoordinator(&fakeCreator{}, nil, true, workers, &seeded)
	if _, err := c.Seal(t.Context(), contracts.SealRequest{FromSession: "lead", Expected: len(names)}); err != nil {
		t.Fatalf("seal: %v", err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		for _, w := range names {
			if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: w, Summary: "ok"}); err != nil {
				t.Errorf("report %s: %v", w, err)
				return
			}
		}
	}()
	for range 500 {
		c.View("lead")
	}
	<-done

	got, ok := c.View("lead")
	if !ok || got.Reported != len(names) || !got.Complete {
		t.Fatalf("final view = %+v ok=%v, want reported=%d complete=true", got, ok, len(names))
	}
}
