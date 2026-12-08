//go:build !windows

package host

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	telegram "github.com/Herrscherd/herrscher-telegram-gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/atomicfile"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const fakeSignInLink = connectorstest.Link + "box"

func newDriveAddRig(t *testing.T) driveRig {
	t.Helper()
	return newDriveRig(t, connectors.Instance{Name: "existing", Kind: connectorstest.KindLinked})
}

type driveCall struct {
	out string
	err error
}

func (r driveRig) callAsync(ctx context.Context, t *testing.T, argv ...string) <-chan driveCall {
	t.Helper()
	done := make(chan driveCall, 1)
	go func() {
		out, _, err := dispatchLiveCommand(ctx, newHostMessages(), isolatedRuntimeDir(t), r.socket, argv)
		done <- driveCall{out: out, err: err}
	}()
	return done
}

func (r driveRig) allowOnly(t *testing.T, subject string) {
	t.Helper()
	pending := onlyPending(t, r.approvals)
	if pending.Tool != approval.VerbTool || pending.Subject != subject {
		t.Fatalf("pending = %+v, want Herrscher(%s)", pending, subject)
	}
	if !answerApproval(r.approvals, pending.ID, approval.Allow) {
		t.Fatal("the question vanished before the operator answered")
	}
}

const serverSettleGuard = 5 * time.Second

func (r driveRig) settleServer(t *testing.T) {
	t.Helper()
	r.stopServing()
	select {
	case <-r.served.released:
	case <-time.After(serverSettleGuard):
		t.Fatal("the command socket still runs a handler after it was stopped")
	}
}

func waitFor(t *testing.T, what string, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ready() {
		if time.Now().After(deadline) {
			t.Fatalf("%s never happened", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (r driveRig) noDrive(t *testing.T, name string) {
	t.Helper()
	parsed, err := contracts.ParseConnectorName(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := connectorService(r.partDir, nil, r.fake.Connector()).Free(t.Context(), parsed); err != nil {
		t.Fatalf("Free(%s) = %v, want neither the catalogue nor the plugin to hold it", name, err)
	}
}

func received(t *testing.T, held <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-held:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s never started", what)
	}
}

func (r driveRig) signInThroughTheOperator(t *testing.T) driveCall {
	t.Helper()
	held, release := r.fake.Hold()
	done := r.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "linked", "--agents", "read")
	r.allowOnly(t, "drive add box --kind linked --agents read")
	received(t, held, "the sign in")
	release()
	call := <-done
	if call.err != nil {
		t.Fatalf("the signed in add failed: %v", call.err)
	}
	return call
}

func TestADriveAddIsPutToTheOperatorEvenForASteward(t *testing.T) {
	rig := newDriveAddRig(t)
	for _, steward := range []bool{false, true} {
		if steward {
			if _, err := rig.store.SetRole("session:s1", "steward", ""); err != nil {
				t.Fatal(err)
			}
		}
		done := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "linked")
		pending := onlyPending(t, rig.approvals)
		if pending.Tool != approval.VerbTool || pending.Subject != "drive add box --kind linked" {
			t.Fatalf("steward %v: pending = %+v, want Herrscher(drive add box --kind dropbox)", steward, pending)
		}
		answerApproval(rig.approvals, pending.ID, approval.Deny)
		if call := <-done; call.err == nil {
			t.Fatalf("steward %v: a refused add reported success: %q", steward, call.out)
		}
	}
}

func TestARefusedDriveAddRunsNothing(t *testing.T) {
	rig := newDriveAddRig(t)
	rig.fake.Hold()
	done := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "linked")
	pending := onlyPending(t, rig.approvals)
	answerApproval(rig.approvals, pending.ID, approval.Deny)
	if call := <-done; call.err == nil {
		t.Fatalf("a refused add reported success: %q", call.out)
	}
	if runs := rig.fake.SignIns(); len(runs) != 0 {
		t.Fatalf("the plugin signed in after a refusal: %d", len(runs))
	}
	rig.noDrive(t, "box")
	for _, notice := range append(rig.events.all(), rig.gateway.received()...) {
		if strings.Contains(notice, connectorstest.Link) {
			t.Fatalf("a refused add sent a sign in link: %q", notice)
		}
	}
}

func TestTheSignInLinkReachesTheGatewaysAndNeverTheAgent(t *testing.T) {
	rig := newDriveAddRig(t)
	call := rig.signInThroughTheOperator(t)

	if strings.Contains(call.out, connectorstest.Link) || strings.Contains(call.out, "http") {
		t.Fatalf("the agent's result holds the link: %q", call.out)
	}
	if !strings.Contains(call.out, "box") {
		t.Fatalf("result = %q, want the connected drive named", call.out)
	}
	private, withdrawn := rig.gateway.operatorPosts()
	if len(private) != 1 || !strings.Contains(private[0], fakeSignInLink) || !strings.HasPrefix(private[0], "chat: ") ||
		!strings.Contains(private[0], connectorstest.Note) {
		t.Fatalf("operator posts = %q, want the link posted once for the operator alone, with how to reach the callback", private)
	}
	if plain := strings.Join(rig.gateway.plainGateway.received(), "\n"); strings.Contains(plain, connectorstest.Link) {
		t.Fatalf("the link went through a port a session reads back: %q", plain)
	}
	if len(withdrawn) != 1 || withdrawn[0] != "private-1" {
		t.Fatalf("withdrawn = %v, want the link post withdrawn once the sign in ended", withdrawn)
	}
	drive, err := rig.catalog.Find("box")
	if err != nil || drive.Kind != connectorstest.KindLinked || drive.Default != connectors.AccessRead {
		t.Fatalf("Find(box) = %+v, %v, want the linked instance with read access", drive, err)
	}
}

func TestTheSignInLinkNeverReachesTheSessionsOwnWatch(t *testing.T) {
	rig := newDriveAddRig(t)
	follower, daemonSide := net.Pipe()
	t.Cleanup(func() { logCleanup(follower.Close()) })
	rig.eventSockets.add(daemonSide)
	received := make(chan string, 64)
	go func() {
		scanner := bufio.NewScanner(follower)
		for scanner.Scan() {
			received <- scanner.Text()
		}
		close(received)
	}()
	rig.signInThroughTheOperator(t)

	if posted := strings.Join(rig.gateway.received(), "\n"); !strings.Contains(posted, fakeSignInLink) {
		t.Fatalf("the session's gateway never got the link: %q", posted)
	}
	watched, err := rig.dispatch(t, "session", "watch", "--name", "s1")
	if err != nil {
		t.Fatalf("session watch: %v", err)
	}
	if strings.Contains(watched, connectorstest.Link) || !strings.Contains(watched, "drive add box") {
		t.Fatalf("session watch as the session = %q, want the add announced and never the link", watched)
	}
	transcript := state.ReadTranscript(discardLogger(), state.TranscriptPath(rig.partDir, "s1"), 0)
	if raw, err := json.Marshal(transcript); err != nil || strings.Contains(string(raw), connectorstest.Link) {
		t.Fatalf("the transcript that session log and session history read holds the link: %s, %v", raw, err)
	}
	for _, line := range followedLines(t, received) {
		var event wireEvent
		if err := json.Unmarshal([]byte(line), &event); err != nil || event.Seq == 0 || strings.Contains(event.Text, connectorstest.Link) {
			t.Fatalf("the events socket sent %q: every event a follower reads carries its seq and never the link", line)
		}
	}
}

func followedLines(t *testing.T, received <-chan string) []string {
	t.Helper()
	var lines []string
	for {
		select {
		case line, open := <-received:
			if !open {
				return lines
			}
			lines = append(lines, line)
		case <-time.After(500 * time.Millisecond):
			if len(lines) == 0 {
				t.Fatal("the follower read nothing: the add was never announced on the events socket")
			}
			return lines
		}
	}
}

func TestASignInIsRefusedWhenNoGatewayKeepsTheLinkFromTheSession(t *testing.T) {
	rig := newDriveAddRig(t)
	plain := &plainGateway{}
	rig.sessions.register("s1", newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: contracts.Degrade(plain)}}, nil, nil, io.Discard))
	rig.fake.Hold()

	out, err := rig.dispatch(t, "drive", "add", "box", "--kind", "linked")
	if err == nil || !strings.Contains(err.Error(), "nowhere safe") {
		t.Fatalf("drive add = %q, %v, want a refusal naming why the link cannot be sent", out, err)
	}
	if pending := pendingApprovals(rig.approvals); len(pending) != 0 {
		t.Fatalf("the operator was asked about a sign in whose link could not be sent: %+v", pending)
	}
	if runs := rig.fake.SignIns(); len(runs) != 0 {
		t.Fatalf("the plugin signed in: %d", len(runs))
	}
	if got := strings.Join(plain.received(), "\n"); strings.Contains(got, connectorstest.Link) {
		t.Fatalf("the link reached a gateway that cannot keep it from the session: %q", got)
	}
}

func TestATelegramOnlySessionMayAskForASignIn(t *testing.T) {
	rig := newDriveAddRig(t)
	rig.sessions.register("s1", newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: contracts.Degrade(&telegram.Gateway{})}}, nil, nil, io.Discard))

	done := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "linked")
	pending := onlyPending(t, rig.approvals)
	if pending.Subject != "drive add box --kind linked" {
		t.Fatalf("pending = %+v, want the sign in put to the operator", pending)
	}
	answerApproval(rig.approvals, pending.ID, approval.Deny)
	if call := <-done; call.err == nil || strings.Contains(call.err.Error(), "nowhere safe") {
		t.Fatalf("drive add = %q, %v, want the operator's refusal, not the gateway's", call.out, call.err)
	}
}

func TestALinkThatCannotBeWithdrawnIsReportedToTheOperatorWithoutTheLink(t *testing.T) {
	rig := newDriveAddRig(t)
	rig.gateway.mu.Lock()
	rig.gateway.withdrawFails = 2
	rig.gateway.mu.Unlock()
	rig.signInThroughTheOperator(t)

	_, withdrawn := rig.gateway.operatorPosts()
	if len(withdrawn) != 2 {
		t.Fatalf("withdraw attempts = %v, want the failed one retried once", withdrawn)
	}
	waitFor(t, "the notice that the link stays", func() bool {
		return strings.Contains(strings.Join(rig.gateway.plainGateway.received(), "\n"), "Delete it by hand")
	})
	if plain := strings.Join(rig.gateway.plainGateway.received(), "\n"); strings.Contains(plain, connectorstest.Link) {
		t.Fatalf("the notice carried the link: %q", plain)
	}
}

func TestALinkWithdrawnOnTheRetryNeedsNoNotice(t *testing.T) {
	rig := newDriveAddRig(t)
	rig.gateway.mu.Lock()
	rig.gateway.withdrawFails = 1
	rig.gateway.mu.Unlock()
	rig.signInThroughTheOperator(t)

	if _, withdrawn := rig.gateway.operatorPosts(); len(withdrawn) != 2 {
		t.Fatalf("withdraw attempts = %v, want a retry after the failure", withdrawn)
	}
	if plain := strings.Join(rig.gateway.plainGateway.received(), "\n"); strings.Contains(plain, "by hand") {
		t.Fatalf("a link withdrawn on the retry was reported as staying: %q", plain)
	}
}

func TestAStartWithdrawsTheLinksAStoppedDaemonLeft(t *testing.T) {
	partDir := t.TempDir()
	ledger := newOperatorPostLedger(partDir)
	left := operatorPostRecord{Gateway: "chat", Conversation: "c1", Message: "private-7", Token: "t-left"}
	stuck := operatorPostRecord{Gateway: "chat", Conversation: "c1", Message: "private-8", Token: "t-stuck"}
	if err := ledger.save([]operatorPostRecord{left, stuck}); err != nil {
		t.Fatal(err)
	}
	gateway := &operatorGateway{}
	refusing := &refusingOperatorGateway{operatorGateway: gateway, stuck: contracts.MessageID(stuck.Message)}

	if _, err := ledger.withdrawLeft(t.Context(), []Deps{{Gateway: contracts.Degrade(refusing)}}, nil); err != nil {
		t.Fatalf("withdrawLeft: %v", err)
	}

	_, withdrawn := gateway.operatorPosts()
	if !slices.Contains(withdrawn, contracts.MessageID(left.Message)) {
		t.Fatalf("withdrawn = %v, want the link the stopped daemon left", withdrawn)
	}
	records, err := ledger.load()
	if err != nil || len(records) != 1 || records[0].Token != stuck.Token || records[0].Attempts != 1 {
		t.Fatalf("ledger = %+v, %v, want only the link that still could not be withdrawn", records, err)
	}
}

type refusingOperatorGateway struct {
	*operatorGateway

	stuck contracts.MessageID
}

func (g *refusingOperatorGateway) WithdrawForOperator(ctx context.Context, conv contracts.Conversation, msg contracts.MessageID) error {
	if msg == g.stuck {
		return errWithdrawRefused
	}
	return g.operatorGateway.WithdrawForOperator(ctx, conv, msg)
}

func TestACorruptLedgerIsSetAsideAndTheNextLinkIsStillNoted(t *testing.T) {
	ledger := newOperatorPostLedger(t.TempDir())
	if err := os.MkdirAll(filepath.Dir(ledger.path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ledger.path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	reserved, err := ledger.reserve([]operatorPostRecord{{Gateway: "chat", Conversation: "c1"}})
	if err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if settleErr := ledger.settle(reserved, []operatorPost{{conv: contracts.Conversation{Gateway: "chat", ID: "c1"}, id: "private-9", token: newRecordToken()}}); settleErr != nil {
		t.Fatalf("settle: %v", settleErr)
	}

	records, err := ledger.load()
	if err != nil || len(records) != 1 || records[0].Gateway != "chat" || records[0].Conversation != "c1" || records[0].Message != "private-9" {
		t.Fatalf("ledger = %+v, %v, want a fresh ledger holding the new link", records, err)
	}
	aside, err := os.Stat(ledger.path + ".corrupt")
	if err != nil || aside.Mode().Perm() != 0o600 {
		t.Fatalf("the corrupt ledger was not set aside readable by the owner alone: %v, %v", aside, err)
	}
	if raw, err := os.ReadFile(ledger.path + ".corrupt"); err != nil || string(raw) != "{not json" {
		t.Fatalf("the corrupt ledger = %q, %v, want its bytes kept", raw, err)
	}
}

func TestASignedInAddIsJournaledAndKeepsNoSecretOfTheHost(t *testing.T) {
	rig := newDriveAddRig(t)
	call := rig.signInThroughTheOperator(t)

	if _, err := os.Stat(filepath.Join(rig.catalog.Dir(), "secrets.json")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a kind that keeps its own credential left a secret with the host: %v", err)
	}
	runs := rig.fake.SignIns()
	if len(runs) != 1 || !runs[0].Linked() || runs[0].Terminal.In != nil || runs[0].Config.Dir != rig.catalog.Dir() || runs[0].Config.Instance.String() != "box" {
		t.Fatalf("sign ins = %+v, want one linked run for box in the family's own directory", runs)
	}
	if strings.Contains(call.out, fakeSignInLink) {
		t.Fatalf("the agent's result holds the link: %q", call.out)
	}
	if entries := rig.journal(t); len(entries) != 1 || entries[0].Op != connectors.OpAdd || entries[0].Outcome != connectors.OutcomeDone || entries[0].Incarnation == "" {
		t.Fatalf("journal = %+v, want one add done under the session's incarnation", entries)
	}
}

func TestACancelledSignInLeavesNothingBehind(t *testing.T) {
	rig := newDriveAddRig(t)
	held, release := rig.fake.Hold()
	defer release()
	ctx, hangUp := context.WithCancel(t.Context())
	done := rig.callAsync(ctx, t, "drive", "add", "box", "--kind", "linked")
	rig.allowOnly(t, "drive add box --kind linked")
	received(t, held, "the sign in")

	hangUp()
	if call := <-done; call.err == nil {
		t.Fatal("a cancelled sign in reported success")
	}
	waitFor(t, "the failed add in the journal", func() bool {
		entries := rig.journal(t)
		return len(entries) == 1 && entries[0].Op == connectors.OpAdd && entries[0].Outcome == connectors.OutcomeFailed
	})
	rig.settleServer(t)
	rig.noDrive(t, "box")
}

func TestASignInNeverOverwritesAnInstanceKeptWhileItWaited(t *testing.T) {
	rig := newDriveAddRig(t)
	held, release := rig.fake.Hold()
	done := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "linked")
	rig.allowOnly(t, "drive add box --kind linked")
	received(t, held, "the sign in")
	kept := filepath.Join(rig.catalog.Dir(), "box.kept")
	if err := os.WriteFile(kept, []byte("theirs"), 0o600); err != nil {
		t.Fatal(err)
	}

	release()
	call := <-done
	if call.err == nil || !strings.Contains(call.err.Error(), "own files already hold") {
		t.Fatalf("the sign in = %q, %v, want it refused on the name taken meanwhile", call.out, call.err)
	}
	if raw, err := os.ReadFile(kept); err != nil || string(raw) != "theirs" {
		t.Fatalf("the kept instance = %q, %v, want the other one untouched", raw, err)
	}
	if _, err := rig.catalog.Find("box"); err == nil {
		t.Fatal("the catalogue recorded an instance whose name was taken while it signed in")
	}
}

func TestAnInstanceListsWhileASignInWaits(t *testing.T) {
	rig := newDriveRig(t, connectors.Instance{Name: "existing", Kind: connectorstest.KindLinked, Default: connectors.AccessRead})
	rig.fake.Put(t, "existing", "a.md", "x")
	held, release := rig.fake.Hold()
	done := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "linked")
	rig.allowOnly(t, "drive add box --kind linked")
	received(t, held, "the sign in")

	listed := rig.callAsync(t.Context(), t, "drive", "ls", "existing")
	select {
	case call := <-listed:
		if call.err != nil || !strings.Contains(call.out, "a.md") {
			t.Fatalf("drive ls = %q, %v", call.out, call.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("drive ls waited on the sign in")
	}
	if !rig.hub.dispatchMu.TryLock() {
		t.Fatal("the waiting sign in holds the hub's dispatch lock")
	}
	rig.hub.dispatchMu.Unlock()
	release()
	if call := <-done; call.err != nil {
		t.Fatalf("the sign in failed: %v", call.err)
	}
}

func TestASecondSignInIsRefusedWhileOneWaits(t *testing.T) {
	rig := newDriveAddRig(t)
	held, release := rig.fake.Hold()
	first := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "linked")
	rig.allowOnly(t, "drive add box --kind linked")
	received(t, held, "the first sign in")

	second := rig.callAsync(t.Context(), t, "drive", "add", "work", "--kind", "linked")
	rig.allowOnly(t, "drive add work --kind linked")
	if call := <-second; call.err == nil || !strings.Contains(call.err.Error(), "another sign in") {
		t.Fatalf("second sign in = %q, %v, want it refused while the first waits", call.out, call.err)
	}
	release()
	if call := <-first; call.err != nil {
		t.Fatalf("the first sign in failed: %v", call.err)
	}
	rig.noDrive(t, "work")
}

func TestAPendingLinkIsInTheLedgerUntilItIsWithdrawn(t *testing.T) {
	rig := newDriveAddRig(t)
	held, release := rig.fake.Hold()
	done := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "linked")
	rig.allowOnly(t, "drive add box --kind linked")
	received(t, held, "the sign in")
	ledger := newOperatorPostLedger(rig.catalog.Dir())
	if ledger.path != filepath.Join(rig.partDir, "drives", "operator-posts.json") {
		t.Fatalf("ledger path = %s, want the one the drives always used", ledger.path)
	}
	waitFor(t, "the link in the ledger", func() bool {
		records, err := ledger.load()
		return err == nil && len(records) == 1 && records[0].Gateway == "chat" && records[0].Conversation == "" && records[0].Message == "private-1"
	})

	release()
	if call := <-done; call.err != nil {
		t.Fatalf("the sign in failed: %v", call.err)
	}
	if _, err := os.Stat(ledger.path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the ledger outlived the withdrawal: %v", err)
	}
}

func TestASecretLookingAddParameterIsRefusedBeforeAnyQuestion(t *testing.T) {
	rig := newDriveAddRig(t)
	for _, argv := range [][]string{
		{"drive", "add", "bucket", "--kind", "keyed", "--region", "eu", "--secret", "hunter2"},
		{"drive", "add", "pd", "--kind", "typed", "--username", "alice", "--password=hunter2"},
		{"drive", "add", "pd", "--kind", "typed", "--username", "alice", "--code", "hunter2"},
		{"drive", "add", "box", "--kind", "linked", "--token", "hunter2"},
	} {
		rig.refusedWithoutAQuestion(t, argv...)
	}
	for _, notice := range rig.events.all() {
		if strings.Contains(notice, "hunter2") {
			t.Fatalf("a secret reached the gateways: %q", notice)
		}
	}
	if runs := rig.fake.SignIns(); len(runs) != 0 {
		t.Fatalf("the plugin signed in: %d", len(runs))
	}
}

func TestATypedSecretInstanceFromASessionPostsTheCommandAndCreatesNothing(t *testing.T) {
	rig := newDriveAddRig(t)
	cases := []struct {
		argv    []string
		command string
	}{
		{
			argv:    []string{"drive", "add", "backups", "--kind", "keyed", "--region", "eu-west-3", "--folders", "my-bucket/herrscher"},
			command: "herrscher drive add backups --kind keyed --folders my-bucket/herrscher --region eu-west-3",
		},
		{
			argv:    []string{"drive", "add", "rapports", "--kind", "keyed", "--folders", "Données/Mon Drive/Rapports 2025,l'équipe $HOME", "--agents", "read"},
			command: "herrscher drive add rapports --kind keyed --folders 'Données/Mon Drive/Rapports 2025,l'\\''équipe $HOME' --agents read",
		},
		{
			argv:    []string{"drive", "add", "pd", "--kind", "typed", "--username", "alice@proton.me"},
			command: "herrscher drive add pd --kind typed --username 'alice@proton.me'",
		},
	}
	for _, tc := range cases {
		done := rig.callAsync(t.Context(), t, tc.argv...)
		rig.allowOnly(t, verbSubject(tc.argv))
		call := <-done
		if call.err != nil {
			t.Fatalf("%v: %v", tc.argv, call.err)
		}
		if !strings.Contains(call.out, tc.argv[2]+" ("+tc.argv[4]+")") {
			t.Fatalf("%v: result = %q, want the agent told which instance the operator was asked for", tc.argv, call.out)
		}
		if !strings.Contains(strings.Join(rig.events.all(), "\n"), "```\n"+tc.command+"\n```") {
			t.Fatalf("%v: notices = %q, want the command %s", tc.argv, rig.events.all(), tc.command)
		}
		rig.noDrive(t, tc.argv[2])
	}
	if runs := rig.fake.SignIns(); len(runs) != 0 {
		t.Fatalf("the plugin signed in: %d", len(runs))
	}
	entries := rig.journal(t)
	if len(entries) != len(cases) {
		t.Fatalf("journal = %+v, want one requested add per case", entries)
	}
	for _, entry := range entries {
		if entry.Op != connectors.OpAdd || entry.Outcome != connectors.OutcomeRequested || entry.Incarnation == "" {
			t.Fatalf("journal entry = %+v, want a requested add under the session's incarnation", entry)
		}
	}
}

func TestAHostileAddValueIsRefusedBeforeAnyQuestion(t *testing.T) {
	rig := newDriveAddRig(t)
	for _, hostile := range []string{"x`; touch PWNED; #", "x'; touch PWNED; #", `x"y`, `x\y`, "x$(id)", "x y", "x;y", "x\ny", "x\ty", "x|y", "x&y", "x>y"} {
		rig.refusedWithoutAQuestion(t, "drive", "add", "backups", "--kind", "keyed", "--region", hostile)
		rig.refusedWithoutAQuestion(t, "drive", "add", "pd", "--kind", "typed", "--username", hostile)
	}
	for _, hostile := range []string{"x`; touch PWNED; #", "x\ny", "x\ty", "x\u202ey", "x\u200by", "a/../b"} {
		rig.refusedWithoutAQuestion(t, "drive", "add", "backups", "--kind", "keyed", "--folders", "bucket/"+hostile)
	}
	for _, notice := range rig.events.all() {
		if strings.Contains(notice, "PWNED") {
			t.Fatalf("a hostile value reached the gateways: %q", notice)
		}
	}
}

func TestALinkHandedAfterTheSignInEndedIsNeverPosted(t *testing.T) {
	rig := newDriveAddRig(t)
	rig.signInThroughTheOperator(t)
	runs := rig.fake.SignIns()
	if len(runs) != 1 {
		t.Fatalf("sign ins = %d, want one", len(runs))
	}
	runs[0].Link(connectorstest.Link+"late", connectorstest.Note)
	private, withdrawn := rig.gateway.operatorPosts()
	if len(private) != 1 || len(withdrawn) != 1 {
		t.Fatalf("operator posts = %q, withdrawn %v, want the late link never posted", private, withdrawn)
	}
	if records, err := newOperatorPostLedger(rig.catalog.Dir()).load(); err != nil || len(records) != 0 {
		t.Fatalf("ledger = %+v, %v, want nothing left behind", records, err)
	}
}

func TestASessionsAddNeedsTheSettingsItsKindRequires(t *testing.T) {
	rig := newDriveAddRig(t)
	rig.refusedWithoutAQuestion(t, "drive", "add", "pd", "--kind", "typed")
	if notices := rig.events.all(); len(notices) != 0 {
		t.Fatalf("an add missing a required setting was announced: %q", notices)
	}
}

func TestASignInIsRefusedBeforeAskingWhileTheLedgerHoldsATokenlessEntry(t *testing.T) {
	rig := newDriveAddRig(t)
	ledger := newOperatorPostLedger(rig.catalog.Dir())
	raw := []byte(`[{"gateway":"chat","conversation":"c1","message":"private-5"}]`)
	if err := os.MkdirAll(filepath.Dir(ledger.path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ledger.path, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	done := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "linked")
	var call driveCall
	select {
	case call = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the refused sign in did not return")
	}
	if call.err == nil {
		t.Fatalf("a sign in started while the ledger holds an entry without a token: %q", call.out)
	}
	if !strings.Contains(call.err.Error(), "holds an entry without a token") {
		t.Fatalf("the refusal = %v, want the ledger refusal", call.err)
	}
	if received := rig.gateway.received(); len(received) != 0 {
		t.Fatalf("the operator was asked before the ledger was checked: %q", received)
	}
	if got, err := os.ReadFile(ledger.path); err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("the ledger after the refusal = %q, %v, want it kept as it was", got, err)
	}
}

func writeTokenlessLedger(t *testing.T, ledger *operatorPostLedger) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(ledger.path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ledger.path, []byte(`[{"gateway":"chat","conversation":"c1","message":"private-5"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestASignInRefusesALedgerThatBrokeAfterTheRequest(t *testing.T) {
	provider := newOAuthProvider(t)
	rig, _ := newOAuthAddRig(t, provider)
	ledger := newOperatorPostLedger(rig.catalog.Dir())

	done := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "oauth", "--agents", "read")
	onlyPending(t, rig.approvals)
	writeTokenlessLedger(t, ledger)
	rig.allowOnly(t, oauthAddSubject)

	var call driveCall
	select {
	case call = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the sign in refused after the approval did not return")
	}
	if call.err == nil || !strings.Contains(call.err.Error(), "holds an entry without a token") {
		t.Fatalf("the sign in after the approval = %v, want the ledger refusal", call.err)
	}
	if private, _ := rig.gateway.operatorPosts(); len(private) != 0 {
		t.Fatalf("a link was sent through a ledger that broke before the approval: %q", private)
	}
}

func TestAStartupFindingAnUnreadableLedgerReportsItsFamily(t *testing.T) {
	provider := newOAuthProvider(t)
	rig, _ := newOAuthAddRig(t, provider)
	writeTokenlessLedger(t, newOperatorPostLedger(rig.catalog.Dir()))

	var reported []string
	rig.hub.connectors.withdrawLeft(t.Context(), func() []Deps { return nil }, func(family string) {
		reported = append(reported, family)
	}, nil)
	if !slices.Equal(reported, []string{"drive"}) {
		t.Fatalf("the startup reported %v, want the drive family once", reported)
	}
}

func TestTheStartupNoticesReadInEnglishAndFrench(t *testing.T) {
	messages := newHostMessages()
	params := map[string]any{noticeParamFamily: "drive"}
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		unreadable := messages.text(lang, noticeLedgerUnreadable, params)
		if !strings.Contains(unreadable, "drive") || strings.Contains(unreadable, "operator-posts") || strings.Contains(unreadable, "selftools.") {
			t.Fatalf("%v ledger notice = %q, want the family and no path or key", lang, unreadable)
		}
		if linked := messages.text(lang, noticeLinkUnrecorded, nil); strings.Contains(linked, "selftools.") || linked == "" {
			t.Fatalf("%v link notice = %q, want its text", lang, linked)
		}
	}
}

func TestALinkThatCannotBeRecordedIsStillWithdrawnAndTheOperatorIsTold(t *testing.T) {
	provider := newOAuthProvider(t)
	rig, _ := newOAuthAddRig(t, provider)
	verbs := rig.hub.connectors.families["drive"]
	var failWrites atomic.Bool
	verbs.ledger.write = func(path string, raw []byte, mode os.FileMode) error {
		if failWrites.Load() {
			return errors.New("the disk is full")
		}
		return atomicfile.Write(path, raw, mode)
	}
	rig.gateway.beforeSend = func() { failWrites.Store(true) }

	done := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "oauth", "--agents", "read")
	rig.allowOnly(t, oauthAddSubject)
	waitFor(t, "the link to reach the operator", func() bool {
		private, _ := rig.gateway.operatorPosts()
		return len(private) > 0
	})
	private, _ := rig.gateway.operatorPosts()
	browse(t, provider.server.Client(), provider.linkIn(private[0]))
	call := <-done
	if call.err != nil {
		t.Fatalf("the sign in failed: %v", call.err)
	}
	if _, withdrawn := rig.gateway.operatorPosts(); len(withdrawn) != 1 {
		t.Fatalf("withdrawn = %v, want the link withdrawn when its sign in ends", withdrawn)
	}
	if !strings.Contains(strings.Join(rig.events.all(), "\n"), "could not be written") {
		t.Fatalf("the operator was not told that the link could not be recorded: %q", rig.events.all())
	}
}

func TestASessionNoticeStaysOnTheEventStreamAndNeverReachesAGateway(t *testing.T) {
	provider := newOAuthProvider(t)
	rig, _ := newOAuthAddRig(t, provider)
	rig.hub.connectors.families["drive"].notices.send("s1", noticeLedgerUnreadable, map[string]any{noticeParamFamily: "drive"})
	if !strings.Contains(strings.Join(rig.events.all(), "\n"), "unreadable") {
		t.Fatalf("the event stream does not carry the notice: %q", rig.events.all())
	}
	if received := rig.gateway.plainGateway.received(); len(received) != 0 {
		t.Fatalf("a gateway conversation received a host notice: %q", received)
	}
	if private, _ := rig.gateway.operatorPosts(); len(private) != 0 {
		t.Fatalf("the operator channel received a host notice that never went through it: %q", private)
	}
}

type recordingGateway struct {
	plainGateway

	calls []string
	mu    sync.Mutex
}

func (g *recordingGateway) record(call string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, call)
}

func (g *recordingGateway) Post(_ context.Context, conv contracts.Conversation, text string) (contracts.MessageID, error) {
	g.record(conv.ID + ": post " + text)
	return "", nil
}

func (g *recordingGateway) Reply(_ context.Context, conv contracts.Conversation, _ contracts.MessageID, text string) (contracts.MessageID, error) {
	g.record(conv.ID + ": reply " + text)
	return "", nil
}

func (g *recordingGateway) React(_ context.Context, conv contracts.Conversation, _ contracts.MessageID, emoji string) error {
	g.record(conv.ID + ": react " + emoji)
	return nil
}

func (g *recordingGateway) Menu(_ context.Context, conv contracts.Conversation, _ contracts.MessageID, text string, _ []contracts.Choice) error {
	g.record(conv.ID + ": menu " + text)
	return nil
}

func (g *recordingGateway) EmitTo(conv contracts.Conversation, event contracts.Event) {
	g.record(conv.ID + ": emit " + event.Text)
}

func (g *recordingGateway) Notify(_ context.Context, conv contracts.Conversation, _ i18n.Language, _ contracts.Notice) (contracts.MessageID, error) {
	g.record(conv.ID + ": notify")
	return "", nil
}

func (g *recordingGateway) Emit(event contracts.Event) {
	g.record("emit " + event.Text)
}

func (g *recordingGateway) received() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.calls)
}

func TestNoConversationOfAnyGatewayReceivesAHostNotice(t *testing.T) {
	provider := newOAuthProvider(t)
	rig, _ := newOAuthAddRig(t, provider)
	var watchers []*recordingGateway
	for index := range 2 {
		name := "watch" + strconv.Itoa(index)
		watcher := &recordingGateway{}
		watchers = append(watchers, watcher)
		rig.sessions.register(name, newSessionDriver(newHostMessages(), clitext.NewMessages(), name, []contracts.GatewaySet{{Gateway: watcher}}, nil, nil, io.Discard))
	}
	notices := rig.hub.connectors.families["drive"].notices
	sessions := []string{"s1", "watch0", "watch1"}
	for _, name := range sessions {
		notices.send(name, noticeLedgerUnreadable, map[string]any{noticeParamFamily: "drive"})
		notices.send(name, noticeLinkUnrecorded, nil)
	}
	if got := len(rig.events.all()); got != 2*len(sessions) {
		t.Fatalf("the event stream carried %d notices, want %d: the notices did not go through hub.announce", got, 2*len(sessions))
	}
	for index, watcher := range watchers {
		if received := watcher.received(); len(received) != 0 {
			t.Fatalf("gateway conversation watch%d received a host notice: %q", index, received)
		}
	}
	if received := rig.gateway.plainGateway.received(); len(received) != 0 {
		t.Fatalf("the rig gateway received a host notice: %q", received)
	}
	if private, _ := rig.gateway.operatorPosts(); len(private) != 0 {
		t.Fatalf("the operator channel received a host notice that never went through it: %q", private)
	}
}
