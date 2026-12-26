package coordination

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
)

func TestReportDeliversBranchRefAndSummaryToParent(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "worker", Worktree: "/wt/worker", Parent: "lead"},
		}, &seeded)

	parent, err := c.Report(t.Context(), contracts.ReportRequest{
		FromSession: "worker", Summary: "module commité, 12 tests verts",
	})
	if err != nil {
		t.Fatalf("report: %v", err)
	}
	if parent != "lead" {
		t.Fatalf("parent inattendu: %q", parent)
	}
	if len(seeded) != 1 {
		t.Fatalf("livraison attendue une fois, got %v", seeded)
	}
	if !strings.HasPrefix(seeded[0], "lead|") {
		t.Fatalf("message livré à la mauvaise session: %q", seeded[0])
	}
	if !strings.Contains(seeded[0], "session/worker") || !strings.Contains(seeded[0], "12 tests verts") {
		t.Fatalf("message de livraison incomplet: %q", seeded[0])
	}
}

func TestADeliveredReportMarksTheWorkerDone(t *testing.T) {
	for name, tc := range map[string]struct {
		delivered bool
		want      []string
	}{
		"delivered": {delivered: true, want: []string{"worker"}},
		"refused":   {},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, giveUp := context.WithCancel(t.Context())
			defer giveUp()
			closer := &fakeCloser{}
			c := newCoordinator(&fakeCreator{}, fakeAgents{}, &fakeWorktrees{clean: true}, fakeSessions{list: []Session{
				{Name: "lead", Worktree: "/wt/lead"},
				{Name: "worker", Worktree: "/wt/worker", Parent: "lead"},
			}}, closer, func(string, string, backlog.Handoff) bool {
				if !tc.delivered {
					giveUp()
				}
				return tc.delivered
			})
			if _, err := c.Report(ctx, contracts.ReportRequest{FromSession: "worker", Summary: "done"}); (err == nil) != tc.delivered {
				t.Fatalf("report err = %v with a delivery %v", err, tc.delivered)
			}
			if !slices.Equal(closer.done, tc.want) {
				t.Fatalf("marked done %q, want %q", closer.done, tc.want)
			}
		})
	}
}

func TestReportWorkerWithoutParentErrors(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]Session{{Name: "orphan", Worktree: "/wt/orphan"}}, &seeded)
	if _, err := c.Report(t.Context(), contracts.ReportRequest{
		FromSession: "orphan", Summary: "x",
	}); err == nil {
		t.Fatalf("worker sans parent devrait échouer")
	}
	if len(seeded) != 0 {
		t.Fatalf("rien ne devrait être livré: %v", seeded)
	}
}

func TestReportUnknownWorkerErrors(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true, nil, &seeded)
	if _, err := c.Report(t.Context(), contracts.ReportRequest{
		FromSession: "ghost", Summary: "x",
	}); err == nil {
		t.Fatalf("worker inconnu devrait échouer")
	}
}

func TestReportParentGoneErrors(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]Session{{Name: "worker", Worktree: "/wt/worker", Parent: "lead"}}, &seeded)
	if _, err := c.Report(t.Context(), contracts.ReportRequest{
		FromSession: "worker", Summary: "x",
	}); err == nil {
		t.Fatalf("parent disparu devrait échouer")
	}
	if len(seeded) != 0 {
		t.Fatalf("rien ne devrait être livré si le parent a disparu: %v", seeded)
	}
}

func TestReportDirtyWorkerRefused(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, false,
		[]Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "worker", Worktree: "/wt/worker", Parent: "lead"},
		}, &seeded)
	if _, err := c.Report(t.Context(), contracts.ReportRequest{
		FromSession: "worker", Summary: "x",
	}); err == nil {
		t.Fatalf("worker non commité devrait être refusé")
	}
	if len(seeded) != 0 {
		t.Fatalf("rien ne devrait être livré depuis un worker sale: %v", seeded)
	}
}

func TestReportCountsSiblingProgress(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
			{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
			{Name: "w3", Worktree: "/wt/w3", Parent: "lead"},
		}, &seeded)

	for _, w := range []string{"w1", "w2", "w3"} {
		if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: w, Summary: "ok"}); err != nil {
			t.Fatalf("report %s: %v", w, err)
		}
	}
	if len(seeded) != 3 {
		t.Fatalf("3 livraisons attendues: %v", seeded)
	}
	if !strings.Contains(seeded[0], "(1/3)") {
		t.Fatalf("premier compte faux: %q", seeded[0])
	}
	if !strings.Contains(seeded[1], "(2/3)") {
		t.Fatalf("deuxième compte faux: %q", seeded[1])
	}
	if !strings.Contains(seeded[2], "(3/3)") || !strings.Contains(seeded[2], "every worker has delivered") {
		t.Fatalf("dernier compte/suffixe faux: %q", seeded[2])
	}
}

func TestReportAllDoneSuffixOnlyOnLast(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
			{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
		}, &seeded)

	if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err != nil {
		t.Fatalf("report w1: %v", err)
	}
	if strings.Contains(seeded[0], "every worker has delivered") {
		t.Fatalf("suffixe prématuré au 1er report: %q", seeded[0])
	}
	if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: "w2", Summary: "ok"}); err != nil {
		t.Fatalf("report w2: %v", err)
	}
	if !strings.Contains(seeded[1], "every worker has delivered") {
		t.Fatalf("suffixe absent au dernier report: %q", seeded[1])
	}
}

func TestReportDoubleReportIdempotent(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
			{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
		}, &seeded)

	for i := range 2 {
		if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err != nil {
			t.Fatalf("report w1 #%d: %v", i, err)
		}
	}
	if !strings.Contains(seeded[1], "(1/2)") {
		t.Fatalf("double report devrait rester (1/2): %q", seeded[1])
	}
	if strings.Contains(seeded[1], "every worker has delivered") {
		t.Fatalf("double report ne doit pas déclencher tous-livrés: %q", seeded[1])
	}
}

func TestReportUnsealedStaysBestEffort(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
		}, &seeded)

	if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err != nil {
		t.Fatalf("report: %v", err)
	}
	if !strings.Contains(seeded[0], "(1/1)") || !strings.Contains(seeded[0], "every worker has delivered") {
		t.Fatalf("unsealed cohort must keep best-effort wording: %q", seeded[0])
	}
	if strings.Contains(seeded[0], "cohort complete") {
		t.Fatalf("unsealed cohort must not claim 'cohort complete': %q", seeded[0])
	}
}

func TestReportRefusesWhenTheWorkerBranchCannotBeRead(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "worker", Worktree: "/wt/worker", Parent: "lead"},
		}, &seeded)
	worktreesOf(t, c).branchErr = errors.New("HEAD detached")

	if _, err := c.Report(t.Context(), contracts.ReportRequest{
		FromSession: "worker", Summary: "module commité",
	}); err == nil {
		t.Fatal("expected refusal when the worker branch cannot be read")
	}
	if len(seeded) != 0 {
		t.Fatalf("seeded = %v, want no delivery to the parent", seeded)
	}
}

func TestReportDoesNotCountAWorkerWhoseBranchCannotBeRead(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
			{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
		}, &seeded)
	fake := worktreesOf(t, c)

	fake.branchErr = errors.New("HEAD detached")
	if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err == nil {
		t.Fatal("expected refusal when the worker branch cannot be read")
	}
	fake.branchErr = nil
	if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: "w2", Summary: "ok"}); err != nil {
		t.Fatalf("report w2: %v", err)
	}
	if len(seeded) != 1 || !strings.Contains(seeded[0], "(1/2)") || strings.Contains(seeded[0], "every worker has delivered") {
		t.Fatalf("w1 refusée ne doit pas compter comme livrée: %v", seeded)
	}
}

func TestReportRollsBackItsCountWhenDeliveryFails(t *testing.T) {
	var seeded []string
	deliver := false
	sessions := []Session{
		{Name: "lead", Worktree: "/wt/lead"},
		{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
		{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
	}
	seed := func(sess, task string, _ backlog.Handoff) bool {
		if !deliver {
			return false
		}
		seeded = append(seeded, sess+"|"+task)
		return true
	}
	c := newCoordinator(&fakeCreator{}, fakeAgents{known: make(map[string]bool)},
		&fakeWorktrees{clean: true}, fakeSessions{list: sessions}, &fakeCloser{}, seed)

	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.Report(cancelled, contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err == nil {
		t.Fatal("expected delivery failure")
	}

	deliver = true
	if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: "w2", Summary: "ok"}); err != nil {
		t.Fatalf("report w2: %v", err)
	}
	if len(seeded) != 1 || !strings.Contains(seeded[0], "(1/2)") {
		t.Fatalf("la livraison échouée de w1 reste comptée: %v", seeded)
	}
}

func TestReportFailedRepeatKeepsEarlierDelivery(t *testing.T) {
	sessions := []Session{
		{Name: "lead", Worktree: "/wt/lead"},
		{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
		{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
	}
	var delivered []string
	calls := 0
	repeatCtx, cancelRepeat := context.WithCancel(t.Context())
	defer cancelRepeat()
	seed := func(_, task string, _ backlog.Handoff) bool {
		calls++
		if calls == 2 {
			cancelRepeat()
			return false
		}
		delivered = append(delivered, task)
		return true
	}
	c := newCoordinator(&fakeCreator{}, fakeAgents{known: make(map[string]bool)},
		&fakeWorktrees{clean: true}, fakeSessions{list: sessions}, &fakeCloser{}, seed)

	if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err != nil {
		t.Fatalf("report w1: %v", err)
	}
	if _, err := c.Report(repeatCtx, contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err == nil {
		t.Fatal("expected the repeated delivery of w1 to fail")
	}
	if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: "w2", Summary: "ok"}); err != nil {
		t.Fatalf("report w2: %v", err)
	}
	last := delivered[len(delivered)-1]
	if !strings.Contains(last, "(2/2)") || !strings.Contains(last, "every worker has delivered") {
		t.Fatalf("la livraison réussie de w1 doit rester comptée: %v", delivered)
	}
}

const concurrentReportWindow = 300 * time.Millisecond

func reportWhileFirstDeliveryBlocked(t *testing.T, first, second, then string) []string {
	t.Helper()
	sessions := []Session{
		{Name: "lead", Worktree: "/wt/lead"},
		{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
		{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
	}
	firstCtx, cancelFirst := context.WithCancel(t.Context())
	defer cancelFirst()
	firstSeen := make(chan struct{})
	secondSeen := make(chan struct{})
	var mu sync.Mutex
	var delivered []string
	calls := 0
	seed := func(_, task string, _ backlog.Handoff) bool {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		switch n {
		case 1:
			close(firstSeen)
			select {
			case <-secondSeen:
			case <-time.After(concurrentReportWindow):
			}
			cancelFirst()
			return false
		case 2:
			close(secondSeen)
		}
		mu.Lock()
		delivered = append(delivered, task)
		mu.Unlock()
		return true
	}
	c := newCoordinator(&fakeCreator{}, fakeAgents{known: make(map[string]bool)},
		&fakeWorktrees{clean: true}, fakeSessions{list: sessions}, &fakeCloser{}, seed)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if _, err := c.Report(firstCtx, contracts.ReportRequest{FromSession: first, Summary: "ok"}); err == nil {
			t.Error("expected the first delivery to fail")
		}
	}()
	<-firstSeen
	go func() {
		defer wg.Done()
		if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: second, Summary: "ok"}); err != nil {
			t.Errorf("report %s: %v", second, err)
		}
	}()
	wg.Wait()

	if then != "" {
		if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: then, Summary: "ok"}); err != nil {
			t.Fatalf("report %s: %v", then, err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	return delivered
}

func TestReportSecondDeliveryOfWorkerSurvivesFailedFirst(t *testing.T) {
	delivered := reportWhileFirstDeliveryBlocked(t, "w1", "w1", "w2")
	last := delivered[len(delivered)-1]
	if !strings.Contains(last, "(2/2)") || !strings.Contains(last, "every worker has delivered") {
		t.Fatalf("la seconde livraison de w1 doit compter après l'échec de la première: %v", delivered)
	}
}

func TestReportFailedDeliveryNeverLeaksACompletedCohort(t *testing.T) {
	delivered := reportWhileFirstDeliveryBlocked(t, "w1", "w2", "")
	for _, msg := range delivered {
		if strings.Contains(msg, "every worker has delivered") {
			t.Fatalf("« tous » annoncé alors que la livraison de w1 a échoué: %v", delivered)
		}
	}
}

func TestReportCancelledWhileTheDeliveryGateIsHeldLeavesNoMark(t *testing.T) {
	sessions := []Session{
		{Name: "lead", Worktree: "/wt/lead"},
		{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
		{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
	}
	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce, releaseOnce sync.Once
	releaseSeed := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseSeed()
	seed := func(_, _ string, _ backlog.Handoff) bool {
		enteredOnce.Do(func() { close(entered) })
		<-release
		return true
	}
	c := newCoordinator(&fakeCreator{}, fakeAgents{known: make(map[string]bool)},
		&fakeWorktrees{clean: true}, fakeSessions{list: sessions}, &fakeCloser{}, seed)

	firstDone := make(chan error, 1)
	go func() {
		_, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: "w1", Summary: "ok"})
		firstDone <- err
	}()
	<-entered

	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	secondDone := make(chan error, 1)
	go func() {
		_, err := c.Report(cancelled, contracts.ReportRequest{FromSession: "w2", Summary: "ok"})
		secondDone <- err
	}()

	select {
	case err := <-secondDone:
		var timeout *deliveryTimeoutError
		if !errors.As(err, &timeout) {
			t.Fatalf("err = %v, want deliveryTimeoutError: an annulled report must not wait for the gate", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the cancelled report waited for the gate instead of giving up")
	}

	c.cohorts.mu.Lock()
	marked := c.cohorts.reported["lead"]["w2"]
	c.cohorts.mu.Unlock()
	if marked {
		t.Fatal("w2 is marked as delivered although its report was cancelled")
	}
	releaseSeed()
	if err := <-firstDone; err != nil {
		t.Fatalf("first report: %v", err)
	}
}

func TestTheLeadIsToldInItsOwnLanguage(t *testing.T) {
	for lang, want := range map[i18n.Language]string{
		i18n.French:  "tous les workers ont livré",
		i18n.English: "every worker has delivered",
	} {
		t.Run(lang.String(), func(t *testing.T) {
			var seeded []string
			c := newTestCoordinator(&fakeCreator{}, nil, true,
				[]Session{
					{Name: "lead", Worktree: "/wt/lead", Language: lang},
					{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
				}, &seeded)

			if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err != nil {
				t.Fatalf("report: %v", err)
			}
			if len(seeded) != 1 || !strings.Contains(seeded[0], want) {
				t.Fatalf("told %v, want one message holding %q", seeded, want)
			}
		})
	}
}
