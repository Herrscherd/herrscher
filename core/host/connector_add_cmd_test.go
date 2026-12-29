//go:build !windows

package host

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

const fakeSignInLink = connectorstest.Link + "box"

func newAddRig(t *testing.T) connRig {
	t.Helper()
	return newConnRig(t, connectors.Instance{Name: "existing", Kind: connectorstest.KindLinked})
}

type connCall struct {
	out string
	err error
}

func (r connRig) callAsync(ctx context.Context, t *testing.T, argv ...string) <-chan connCall {
	t.Helper()
	done := make(chan connCall, 1)
	go func() {
		out, err := daemonlink.Dispatch(ctx, isolatedRuntimeDir(t), r.socket, argv)
		done <- connCall{out: out, err: err}
	}()
	return done
}

func (r connRig) allowOnly(t *testing.T, subject string) {
	t.Helper()
	pending := onlyPending(t, r.approvals)
	if pending.Request.Tool != approval.VerbTool || pending.Request.Subject != subject {
		t.Fatalf("pending = %+v, want Herrscher(%s)", pending, subject)
	}
	if !answerApproval(r.approvals, pending.ID, approval.Allow) {
		t.Fatal("the question vanished before the operator answered")
	}
}

const serverSettleGuard = 5 * time.Second

func (r connRig) settleServer(t *testing.T) {
	t.Helper()
	r.stopServing()
	select {
	case <-r.served.Released:
	case <-time.After(serverSettleGuard):
		t.Fatal("the command socket still runs a handler after it was stopped")
	}
}

func (r connRig) noInstance(t *testing.T, name string) {
	t.Helper()
	parsed, err := contracts.ParseConnectorName(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := connectionview.Service(r.partDir, nil, r.fake.Connector()).Free(t.Context(), parsed); err != nil {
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

func (r connRig) signInThroughTheOperator(t *testing.T) connCall {
	t.Helper()
	held, release := r.fake.Hold()
	done := r.callAsync(WithLocalOperator(t.Context()), t, "alpha", "add", "box", "--kind", "linked", "--agents", "read")
	r.allowOnly(t, "alpha add box --kind linked --agents read")
	received(t, held, "the sign in")
	release()
	call := <-done
	if call.err != nil {
		t.Fatalf("the signed in add failed: %v", call.err)
	}
	return call
}

func TestADriveAddIsPutToTheOperatorEvenForASteward(t *testing.T) {
	rig := newAddRig(t)
	for _, steward := range []bool{false, true} {
		if steward {
			if _, err := rig.store.SetRole("session:s1", "steward", ""); err != nil {
				t.Fatal(err)
			}
		}
		done := rig.callAsync(t.Context(), t, "alpha", "add", "box", "--kind", "linked")
		pending := onlyPending(t, rig.approvals)
		if pending.Request.Tool != approval.VerbTool || pending.Request.Subject != "alpha add box --kind linked" {
			t.Fatalf("steward %v: pending = %+v, want Herrscher(alpha add box --kind dropbox)", steward, pending)
		}
		answerApproval(rig.approvals, pending.ID, approval.Deny)
		if call := <-done; call.err == nil {
			t.Fatalf("steward %v: a refused add reported success: %q", steward, call.out)
		}
	}
}

func TestARefusedDriveAddRunsNothing(t *testing.T) {
	rig := newAddRig(t)
	rig.fake.Hold()
	done := rig.callAsync(t.Context(), t, "alpha", "add", "box", "--kind", "linked")
	pending := onlyPending(t, rig.approvals)
	answerApproval(rig.approvals, pending.ID, approval.Deny)
	if call := <-done; call.err == nil {
		t.Fatalf("a refused add reported success: %q", call.out)
	}
	if runs := rig.fake.SignIns(); len(runs) != 0 {
		t.Fatalf("the plugin signed in after a refusal: %d", len(runs))
	}
	rig.noInstance(t, "box")
	for _, notice := range append(rig.events.all(), rig.gateway.received()...) {
		if strings.Contains(notice, connectorstest.Link) {
			t.Fatalf("a refused add sent a sign in link: %q", notice)
		}
	}
}

func TestTheSignInLinkReachesTheGatewaysAndNeverTheAgent(t *testing.T) {
	rig := newAddRig(t)
	call := rig.signInThroughTheOperator(t)

	if strings.Contains(call.out, connectorstest.Link) || strings.Contains(call.out, "http") {
		t.Fatalf("the agent's result holds the link: %q", call.out)
	}
	if !strings.Contains(call.out, "box") {
		t.Fatalf("result = %q, want the connected alpha named", call.out)
	}
	private, withdrawn := rig.gateway.operatorPosts()
	if len(private) != 1 || !strings.Contains(private[0], fakeSignInLink) || !strings.HasPrefix(private[0], "chat: ") {
		t.Fatalf("operator posts = %q, want the link posted once for the operator alone", private)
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
	rig := newAddRig(t)
	follower, daemonSide := net.Pipe()
	t.Cleanup(func() { obs.LogCleanup(follower.Close()) })
	rig.eventSockets.Attach(daemonSide, func() {})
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
	if strings.Contains(watched, connectorstest.Link) || !strings.Contains(watched, "alpha add box") {
		t.Fatalf("session watch as the session = %q, want the add announced and never the link", watched)
	}
	transcript := transcripts.Read(discardLogger(), transcripts.Path(rig.partDir, "s1"), 0)
	if raw, err := json.Marshal(transcript); err != nil || strings.Contains(string(raw), connectorstest.Link) {
		t.Fatalf("the transcript that session log and session history read holds the link: %s, %v", raw, err)
	}
	awaitSignal(t, pollEvery(t, time.Millisecond), "the add reaches the events socket", func() bool {
		return len(received) > 0
	})
	obs.LogCleanup(daemonSide.Close())
	for _, line := range followedLines(received) {
		var event contracts.EventFrame
		if err := json.Unmarshal([]byte(line), &event); err != nil || event.Seq == 0 || strings.Contains(eventview.Of(event.Event).Text, connectorstest.Link) {
			t.Fatalf("the events socket sent %q: every event a follower reads carries its seq and never the link", line)
		}
	}
}

func followedLines(received <-chan string) []string {
	var lines []string
	for line := range received {
		lines = append(lines, line)
	}
	return lines
}

func TestASignInIsRefusedWhenNoGatewayKeepsTheLinkFromTheSession(t *testing.T) {
	rig := newAddRig(t)
	plain := &plainGateway{}
	rig.sessions.register(startedSessionDriver(t, "s1", []plugin.GatewaySet{{Gateway: gateway.Degrade(plain)}}))
	rig.fake.Hold()

	out, err := rig.dispatch(t, "alpha", "add", "box", "--kind", "linked")
	if err == nil || !strings.Contains(err.Error(), "nowhere safe") {
		t.Fatalf("alpha add = %q, %v, want a refusal naming why the link cannot be sent", out, err)
	}
	if pending := rig.approvals.Waiting(); len(pending) != 0 {
		t.Fatalf("the operator was asked about a sign in whose link could not be sent: %+v", pending)
	}
	if runs := rig.fake.SignIns(); len(runs) != 0 {
		t.Fatalf("the plugin signed in: %d", len(runs))
	}
	if got := strings.Join(plain.received(), "\n"); strings.Contains(got, connectorstest.Link) {
		t.Fatalf("the link reached a gateway that cannot keep it from the session: %q", got)
	}
}

func TestAnOperatorChannelSessionMayAskForASignIn(t *testing.T) {
	rig := newAddRig(t)
	rig.sessions.register(startedSessionDriver(t, "s1", []plugin.GatewaySet{{Gateway: gateway.Degrade(&operatorGateway{})}}))

	done := rig.callAsync(t.Context(), t, "alpha", "add", "box", "--kind", "linked")
	pending := onlyPending(t, rig.approvals)
	if pending.Request.Subject != "alpha add box --kind linked" {
		t.Fatalf("pending = %+v, want the sign in put to the operator", pending)
	}
	answerApproval(rig.approvals, pending.ID, approval.Deny)
	if call := <-done; call.err == nil || strings.Contains(call.err.Error(), "nowhere safe") {
		t.Fatalf("alpha add = %q, %v, want the operator's refusal, not the gateway's", call.out, call.err)
	}
}

func TestALinkThatCannotBeWithdrawnIsReportedToTheOperatorWithoutTheLink(t *testing.T) {
	rig := newAddRig(t)
	rig.gateway.mu.Lock()
	rig.gateway.withdrawFails = 2
	rig.gateway.mu.Unlock()
	rig.signInThroughTheOperator(t)

	_, withdrawn := rig.gateway.operatorPosts()
	if len(withdrawn) != 2 {
		t.Fatalf("withdraw attempts = %v, want the failed one retried once", withdrawn)
	}
	awaitSignal(t, rig.gateway.changes(), "the notice that the link stays", func() bool {
		return strings.Contains(strings.Join(rig.gateway.plainGateway.received(), "\n"), "Delete it by hand")
	})
	if plain := strings.Join(rig.gateway.plainGateway.received(), "\n"); strings.Contains(plain, connectorstest.Link) {
		t.Fatalf("the notice carried the link: %q", plain)
	}
}

func TestALinkWithdrawnOnTheRetryNeedsNoNotice(t *testing.T) {
	rig := newAddRig(t)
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

func TestASignedInAddIsJournaledAndKeepsNoSecretOfTheHost(t *testing.T) {
	rig := newAddRig(t)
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
	rig := newAddRig(t)
	held, release := rig.fake.Hold()
	defer release()
	ctx, hangUp := context.WithCancel(WithLocalOperator(t.Context()))
	done := rig.callAsync(ctx, t, "alpha", "add", "box", "--kind", "linked")
	rig.allowOnly(t, "alpha add box --kind linked")
	received(t, held, "the sign in")

	hangUp()
	if call := <-done; call.err == nil {
		t.Fatal("a cancelled sign in reported success")
	}
	rig.settleServer(t)
	entries := rig.journal(t)
	if len(entries) != 1 || entries[0].Op != connectors.OpAdd || entries[0].Outcome != connectors.OutcomeFailed {
		t.Fatalf("journal after the cancelled sign in = %+v, want one failed add", entries)
	}
	rig.noInstance(t, "box")
}

func TestASignInNeverOverwritesAnInstanceKeptWhileItWaited(t *testing.T) {
	rig := newAddRig(t)
	held, release := rig.fake.Hold()
	done := rig.callAsync(t.Context(), t, "alpha", "add", "box", "--kind", "linked")
	rig.allowOnly(t, "alpha add box --kind linked")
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
	rig := newConnRig(t, connectors.Instance{Name: "existing", Kind: connectorstest.KindLinked, Default: connectors.AccessRead})
	rig.fake.Put(t, "existing", "a.md", "x")
	held, release := rig.fake.Hold()
	done := rig.callAsync(t.Context(), t, "alpha", "add", "box", "--kind", "linked")
	rig.allowOnly(t, "alpha add box --kind linked")
	received(t, held, "the sign in")

	listed := rig.callAsync(t.Context(), t, "alpha", "ls", "existing")
	select {
	case call := <-listed:
		if call.err != nil || !strings.Contains(call.out, "a.md") {
			t.Fatalf("alpha ls = %q, %v", call.out, call.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("alpha ls waited on the sign in")
	}
	requireDispatchFree(t, rig.hub, "the waiting sign in holds the hub's dispatch lock")
	release()
	if call := <-done; call.err != nil {
		t.Fatalf("the sign in failed: %v", call.err)
	}
}

func TestASecondSignInIsRefusedWhileOneWaits(t *testing.T) {
	rig := newAddRig(t)
	held, release := rig.fake.Hold()
	first := rig.callAsync(WithLocalOperator(t.Context()), t, "alpha", "add", "box", "--kind", "linked")
	rig.allowOnly(t, "alpha add box --kind linked")
	received(t, held, "the first sign in")

	second := rig.callAsync(WithLocalOperator(t.Context()), t, "alpha", "add", "instance-1", "--kind", "linked")
	rig.allowOnly(t, "alpha add instance-1 --kind linked")
	if call := <-second; call.err == nil || !strings.Contains(call.err.Error(), "another sign in") {
		t.Fatalf("second sign in = %q, %v, want it refused while the first waits", call.out, call.err)
	}
	release()
	if call := <-first; call.err != nil {
		t.Fatalf("the first sign in failed: %v", call.err)
	}
	rig.noInstance(t, "instance-1")
}

func TestAPendingLinkIsInTheLedgerUntilItIsWithdrawn(t *testing.T) {
	rig := newAddRig(t)
	held, release := rig.fake.Hold()
	done := rig.callAsync(t.Context(), t, "alpha", "add", "box", "--kind", "linked")
	rig.allowOnly(t, "alpha add box --kind linked")
	received(t, held, "the sign in")
	dir := filepath.Join(rig.partDir, "alphas")
	awaitLinkNoted(t, dir)
	records := notedPosts(t, dir)
	if len(records) != 1 || records[0].Gateway != "chat" || records[0].Conversation != "" || records[0].Message != "private-1" {
		t.Fatalf("ledger after the link = %+v, want the chat link alone with its message", records)
	}

	release()
	if call := <-done; call.err != nil {
		t.Fatalf("the sign in failed: %v", call.err)
	}
	if _, err := os.Stat(ledgerFile(dir)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the ledger outlived the withdrawal: %v", err)
	}
}

func TestASecretLookingAddParameterIsRefusedBeforeAnyQuestion(t *testing.T) {
	rig := newAddRig(t)
	for _, argv := range [][]string{
		{"alpha", "add", "bucket", "--kind", "keyed", "--region", "eu", "--secret", "hunter2"},
		{"alpha", "add", "pd", "--kind", "typed", "--username", "alice", "--password=hunter2"},
		{"alpha", "add", "pd", "--kind", "typed", "--username", "alice", "--code", "hunter2"},
		{"alpha", "add", "box", "--kind", "linked", "--token", "hunter2"},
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
	rig := newAddRig(t)
	cases := []struct {
		argv    []string
		command string
	}{
		{
			argv:    []string{"alpha", "add", "backups", "--kind", "keyed", "--region", "eu-west-3", "--folders", "my-bucket/herrscher"},
			command: "herrscher alpha add backups --kind keyed --folders my-bucket/herrscher --region eu-west-3",
		},
		{
			argv:    []string{"alpha", "add", "rapports", "--kind", "keyed", "--folders", "Données/Projets/Rapports 2025,l'équipe $HOME", "--agents", "read"},
			command: "herrscher alpha add rapports --kind keyed --folders 'Données/Projets/Rapports 2025,l'\\''équipe $HOME' --agents read",
		},
		{
			argv:    []string{"alpha", "add", "pd", "--kind", "typed", "--username", "alice@example.test"},
			command: "herrscher alpha add pd --kind typed --username alice@example.test",
		},
	}
	for _, tc := range cases {
		done := rig.callAsync(t.Context(), t, tc.argv...)
		rig.allowOnly(t, cli.CommandLine(tc.argv))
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
		rig.noInstance(t, tc.argv[2])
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
	rig := newAddRig(t)
	for _, hostile := range []string{"x`; touch PWNED; #", "x'; touch PWNED; #", `x"y`, `x\y`, "x$(id)", "x y", "x;y", "x\ny", "x\ty", "x|y", "x&y", "x>y"} {
		rig.refusedWithoutAQuestion(t, "alpha", "add", "backups", "--kind", "keyed", "--region", hostile)
		rig.refusedWithoutAQuestion(t, "alpha", "add", "pd", "--kind", "typed", "--username", hostile)
	}
	for _, hostile := range []string{"x`; touch PWNED; #", "x\ny", "x\ty", "x\u202ey", "x\u200by", "a/../b"} {
		rig.refusedWithoutAQuestion(t, "alpha", "add", "backups", "--kind", "keyed", "--folders", "bucket/"+hostile)
	}
	for _, notice := range rig.events.all() {
		if strings.Contains(notice, "PWNED") {
			t.Fatalf("a hostile value reached the gateways: %q", notice)
		}
	}
}

func TestALinkHandedAfterTheSignInEndedIsNeverPosted(t *testing.T) {
	rig := newAddRig(t)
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
	if records := notedPosts(t, rig.catalog.Dir()); len(records) != 0 {
		t.Fatalf("ledger = %+v, want nothing left behind", records)
	}
}

func TestASessionsAddNeedsTheSettingsItsKindRequires(t *testing.T) {
	rig := newAddRig(t)
	rig.refusedWithoutAQuestion(t, "alpha", "add", "pd", "--kind", "typed")
	if notices := rig.events.all(); len(notices) != 0 {
		t.Fatalf("an add missing a required setting was announced: %q", notices)
	}
}

func TestASignInIsRefusedBeforeAskingWhileTheLedgerHoldsATokenlessEntry(t *testing.T) {
	rig := newAddRig(t)
	writeTokenlessLedger(t, rig.catalog.Dir())
	path := ledgerFile(rig.catalog.Dir())
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	done := rig.callAsync(t.Context(), t, "alpha", "add", "box", "--kind", "linked")
	var call connCall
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
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("the ledger after the refusal = %q, %v, want it kept as it was", got, err)
	}
}

func TestASignInRefusesALedgerThatBrokeAfterTheRequest(t *testing.T) {
	provider := newOAuthProvider(t)
	rig, _ := newOAuthAddRig(t, provider)
	done := rig.callAsync(t.Context(), t, "alpha", "add", "box", "--kind", "oauth", "--agents", "read")
	onlyPending(t, rig.approvals)
	writeTokenlessLedger(t, rig.catalog.Dir())
	rig.allowOnly(t, oauthAddSubject)

	var call connCall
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
	writeTokenlessLedger(t, rig.catalog.Dir())

	rig.families.WithdrawLeft(t.Context(), func() []gateway.Gateway { return nil })
	want := []string{"s1: " + renderNoticeIn(t, i18n.English, ledgerUnreadable())}
	if reported := rig.events.all(); !slices.Equal(reported, want) {
		t.Fatalf("the startup reported %q, want the alpha family once: %q", reported, want)
	}
}

func TestTheStartupNoticesReadInEnglishAndFrench(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		unreadable := renderNoticeIn(t, lang, ledgerUnreadable())
		if !strings.Contains(unreadable, "alpha") || strings.Contains(unreadable, "operator-posts") || strings.Contains(unreadable, "ledger_unreadable") {
			t.Fatalf("%v ledger notice = %q, want the family and no path or key", lang, unreadable)
		}
		if linked := renderNoticeIn(t, lang, contracts.Notice{Code: contracts.CodeConnectorLinkUnrecorded}); strings.Contains(linked, "link_unrecorded") || linked == "" {
			t.Fatalf("%v link notice = %q, want its text", lang, linked)
		}
	}
}

func TestALinkThatCannotBeRecordedIsStillWithdrawnAndTheOperatorIsTold(t *testing.T) {
	provider := newOAuthProvider(t)
	rig, _ := newOAuthAddRig(t, provider)
	rig.gateway.beforeSend = func() { breakLedger(t, rig.catalog.Dir()) }

	done := rig.callAsync(WithLocalOperator(t.Context()), t, "alpha", "add", "box", "--kind", "oauth", "--agents", "read")
	rig.allowOnly(t, oauthAddSubject)
	awaitSignal(t, rig.gateway.changes(), "the link to reach the operator", func() bool {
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
	rig.sessions.notices.Announce("s1", ledgerUnreadable())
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
	g.record(conv.ID + ": emit " + eventText(event))
}

func (g *recordingGateway) Notify(_ context.Context, conv contracts.Conversation, _ i18n.Language, _ contracts.Notice) (contracts.MessageID, error) {
	g.record(conv.ID + ": notify")
	return "", nil
}

func (g *recordingGateway) Emit(event contracts.Event) {
	g.record("emit " + eventText(event))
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
		rig.sessions.register(startedSessionDriver(t, name, []plugin.GatewaySet{{Gateway: watcher}}))
	}
	sessions := []string{"s1", "watch0", "watch1"}
	for _, name := range sessions {
		rig.sessions.notices.Announce(name, ledgerUnreadable())
		rig.sessions.notices.Announce(name, contracts.Notice{Code: contracts.CodeConnectorLinkUnrecorded})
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

func requireDispatchFree(t *testing.T, h *hub, held string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := h.presence.Reconciling(ctx, func(context.Context) error { return nil }); err != nil {
		t.Fatalf("%s: %v", held, err)
	}
}
