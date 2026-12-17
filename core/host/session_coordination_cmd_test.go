package host

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func coordinationRegistry(t *testing.T, coord contracts.Coordinator) (*cli.Registry, context.Context) {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	var verbs cli.Declared
	addSessionCoordinationVerbs(&verbs, newHostMessages(), clitext.NewMessages(), &coordinatorSlot{coord: coord})
	if err := verbs.AddTo(reg); err != nil {
		t.Fatal(err)
	}
	return reg, context.WithValue(t.Context(), corePrincipalKey{}, authz.SessionPrincipal("lead"))
}

func TestSessionDelegateForwardsTheCallerAndReportsTheWorker(t *testing.T) {
	rc := &recordingCoord{}
	reg, ctx := coordinationRegistry(t, rc)
	res, err := reg.Run(ctx, []string{nsSession, verbDelegate}, contracts.Input{Args: map[string]string{paramAgent: "scripter", paramTask: "lis le dépôt", paramRole: "research"}})
	if err != nil {
		t.Fatal(err)
	}
	want := contracts.DelegateRequest{FromSession: "lead", ToAgent: "scripter", Task: "lis le dépôt", Role: "research"}
	if len(rc.delegates) != 1 || rc.delegates[0] != want {
		t.Fatalf("Delegate requests = %+v, want [%+v]", rc.delegates, want)
	}
	reply, isText := res.Data().(string)
	if !isText || !strings.Contains(reply, "scripter-w") {
		t.Fatalf("reply = %q, want the worker session named", reply)
	}
}

func TestSessionFanoutSpawnsOneWorkerPerPositionalTask(t *testing.T) {
	rc := &recordingCoord{}
	reg, ctx := coordinationRegistry(t, rc)
	_, err := reg.Run(ctx, []string{nsSession, verbFanout}, contracts.Input{Args: map[string]string{paramAgent: "scripter"}, Rest: []string{"module A", "module B"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rc.fanouts) != 1 || !slices.Equal(rc.fanouts[0].Tasks, []string{"module A", "module B"}) || rc.fanouts[0].FromSession != "lead" {
		t.Fatalf("FanOut requests = %+v, want the two tasks from lead", rc.fanouts)
	}
}

func TestSessionSealRefusesACountThatIsNotANumber(t *testing.T) {
	rc := &recordingCoord{}
	reg, ctx := coordinationRegistry(t, rc)
	_, err := reg.Run(ctx, []string{nsSession, verbSeal}, contracts.Input{Args: map[string]string{paramExpect: "trois"}})
	if !errors.Is(err, errCoordinationExpectNumber) {
		t.Fatalf("err = %v, want errCoordinationExpectNumber", err)
	}
	if len(rc.seals) != 0 {
		t.Fatalf("Seal calls = %d, want none", len(rc.seals))
	}
}

func TestSessionCoordinationNeedsACallerSession(t *testing.T) {
	rc := &recordingCoord{}
	reg := cli.NewRegistry(clitext.NewMessages())
	var verbs cli.Declared
	addSessionCoordinationVerbs(&verbs, newHostMessages(), clitext.NewMessages(), &coordinatorSlot{coord: rc})
	if err := verbs.AddTo(reg); err != nil {
		t.Fatal(err)
	}
	_, err := reg.Run(t.Context(), []string{nsSession, verbDone}, contracts.Input{Args: map[string]string{paramSummary: "fini"}})
	if !errors.Is(err, errCoordinationNoCaller) {
		t.Fatalf("err = %v, want errCoordinationNoCaller", err)
	}
	if len(rc.reports) != 0 {
		t.Fatalf("Report calls = %d, want none", len(rc.reports))
	}
}

func TestSessionCoordinationWithoutAWiredCoordinatorIsRefused(t *testing.T) {
	reg, ctx := coordinationRegistry(t, nil)
	_, err := reg.Run(ctx, []string{nsSession, verbMerge}, contracts.Input{Args: map[string]string{paramWorker: "w"}})
	if !errors.Is(err, errCoordinationNoCoordinator) {
		t.Fatalf("err = %v, want errCoordinationNoCoordinator", err)
	}
}

func TestSessionCoordinationKeepsTheCoordinatorRefusal(t *testing.T) {
	cause := errors.New("worker already merged")
	reg, ctx := coordinationRegistry(t, &refusingMergeCoord{recordingCoord: &recordingCoord{}, err: cause})
	_, err := reg.Run(ctx, []string{nsSession, verbMerge}, contracts.Input{Args: map[string]string{paramWorker: "w"}})
	if !errors.Is(err, cause) {
		t.Fatalf("err = %v, want the coordinator refusal kept in the chain", err)
	}
}

type refusingMergeCoord struct {
	*recordingCoord

	err error
}

func (r *refusingMergeCoord) Merge(context.Context, contracts.MergeRequest) (string, error) {
	return "", r.err
}

func TestSessionCoordinationRefusesAHumanMemberWithoutASession(t *testing.T) {
	rc := &recordingCoord{}
	reg, _ := coordinationRegistry(t, rc)
	ctx := context.WithValue(t.Context(), corePrincipalKey{}, authz.DevicePrincipal("member"))
	_, err := reg.Run(ctx, []string{nsSession, verbMerge}, contracts.Input{Args: map[string]string{paramWorker: "w"}})
	if !errors.Is(err, errCoordinationNoCaller) {
		t.Fatalf("err = %v, want errCoordinationNoCaller", err)
	}
}

type reentrantSealCoord struct {
	*recordingCoord

	h *hub
}

func (r *reentrantSealCoord) Seal(ctx context.Context, req contracts.SealRequest) (string, error) {
	r.h.dispatchMu.Lock()
	defer r.h.dispatchMu.Unlock()
	return r.recordingCoord.Seal(ctx, req)
}

func TestHubDispatchSessionCoordinationAllowsCoordinatorReentry(t *testing.T) {
	h := testHub(t, &hub{messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, reg: cli.NewRegistry(clitext.NewMessages())})
	var verbs cli.Declared
	addSessionCoordinationVerbs(&verbs, h.messages, h.cliMessages, &coordinatorSlot{coord: &reentrantSealCoord{recordingCoord: &recordingCoord{}, h: h}})
	if err := verbs.AddTo(h.reg); err != nil {
		t.Fatal(err)
	}
	ctx := context.WithValue(WithLocalOperator(context.Background()), corePrincipalKey{}, authz.SessionPrincipal("lead"))

	done := make(chan struct{})
	var err error
	go func() {
		_, err = h.Dispatch(ctx, []string{nsSession, verbSeal, "--expected=1"})
		close(done)
	}()

	select {
	case <-done:
		if err != nil {
			t.Fatalf("Dispatch err = %v, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("session seal held dispatchMu across coordinator re-entry")
	}
}
