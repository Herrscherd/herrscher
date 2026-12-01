//go:build !windows

package host

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	telegram "github.com/Herrscherd/herrscher-telegram-gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/drives"
	"github.com/Herrscherd/herrscher/core/drives/drivestest"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const fakeSignInLink = "http://127.0.0.1:53682/auth?state=fakestate"

func newDriveAddRig(t *testing.T) driveRig {
	t.Helper()
	return newDriveRig(t, drives.Drive{Name: "existing", Kind: drives.KindGoogleDrive})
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
	if _, err := r.catalog.Find(name); !isDriveNotFound(err) {
		t.Fatalf("Find(%s) = %v, want no such drive", name, err)
	}
	if held, err := r.catalog.HasRemote(mustDriveName(t, name)); err != nil || held {
		t.Fatalf("the rclone configuration holds %s: %v, %v", name, held, err)
	}
}

func isDriveNotFound(err error) bool {
	_, missing := errors.AsType[*drives.NotFoundError](err)
	return missing
}

func mustDriveName(t *testing.T, raw string) drives.Name {
	t.Helper()
	name, err := drives.ParseName(raw)
	if err != nil {
		t.Fatal(err)
	}
	return name
}

func (r driveRig) signInThroughTheOperator(t *testing.T) driveCall {
	t.Helper()
	signIn := r.fake.HoldSignIns(t)
	done := r.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "dropbox", "--agents", "read")
	r.allowOnly(t, "drive add box --kind dropbox --agents read")
	waitFor(t, "the sign in", signIn.Started)
	signIn.Complete(t)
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
		done := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "dropbox")
		pending := onlyPending(t, rig.approvals)
		if pending.Tool != approval.VerbTool || pending.Subject != "drive add box --kind dropbox" {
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
	rig.fake.HoldSignIns(t)
	done := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "gdrive")
	pending := onlyPending(t, rig.approvals)
	answerApproval(rig.approvals, pending.ID, approval.Deny)
	if call := <-done; call.err == nil {
		t.Fatalf("a refused add reported success: %q", call.out)
	}
	if runs := rig.fake.Runs(t); len(runs) != 0 {
		t.Fatalf("rclone ran after a refusal: %q", runs)
	}
	rig.noDrive(t, "box")
	for _, notice := range append(rig.events.all(), rig.gateway.received()...) {
		if strings.Contains(notice, "53682") {
			t.Fatalf("a refused add sent a sign in link: %q", notice)
		}
	}
}

func TestTheSignInLinkReachesTheGatewaysAndNeverTheAgent(t *testing.T) {
	rig := newDriveAddRig(t)
	call := rig.signInThroughTheOperator(t)

	if strings.Contains(call.out, "53682") || strings.Contains(call.out, "http") {
		t.Fatalf("the agent's result holds the link: %q", call.out)
	}
	if !strings.Contains(call.out, "box") {
		t.Fatalf("result = %q, want the connected drive named", call.out)
	}
	private, withdrawn := rig.gateway.operatorPosts()
	if len(private) != 1 || !strings.Contains(private[0], fakeSignInLink) || !strings.HasPrefix(private[0], "chat: ") ||
		!strings.Contains(private[0], "ssh -L 53682:127.0.0.1:53682") || !strings.Contains(private[0], "http://localhost:53682") {
		t.Fatalf("operator posts = %q, want the link posted once for the operator alone, with how to reach the callback", private)
	}
	if plain := strings.Join(rig.gateway.plainGateway.received(), "\n"); strings.Contains(plain, "53682") {
		t.Fatalf("the link went through a port a session reads back: %q", plain)
	}
	if len(withdrawn) != 1 || withdrawn[0] != "private-1" {
		t.Fatalf("withdrawn = %v, want the link post withdrawn once the sign in ended", withdrawn)
	}
	drive, err := rig.catalog.Find("box")
	if err != nil || drive.Kind != drives.KindDropbox || drive.Default != drives.AccessRead {
		t.Fatalf("Find(box) = %+v, %v, want the dropbox drive with read access", drive, err)
	}
}

func TestTheSignInTokenNeverLeavesRclone(t *testing.T) {
	rig := newDriveAddRig(t)
	call := rig.signInThroughTheOperator(t)

	config, err := os.ReadFile(rig.catalog.RcloneConfig())
	if err != nil || !strings.Contains(string(config), drivestest.SignInProof) {
		t.Fatalf("the configuration does not hold the token rclone wrote: %q, %v", config, err)
	}
	journal, err := json.Marshal(rig.journal(t))
	if err != nil {
		t.Fatal(err)
	}
	logged, err := rig.dispatch(t, "drive", "log")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{
		"result":  call.out,
		"journal": string(journal),
		"log":     logged,
		"argv":    strings.Join(argvLines(rig.fake.Runs(t)), "\n"),
		"notices": strings.Join(rig.events.all(), "\n"),
		"gateway": strings.Join(rig.gateway.received(), "\n"),
	}
	for where, text := range seen {
		if strings.Contains(text, drivestest.SignInProof) {
			t.Fatalf("the token reached the %s: %q", where, text)
		}
	}
	if entries := rig.journal(t); len(entries) != 1 || entries[0].Op != drives.OpAdd || entries[0].Outcome != drives.OutcomeDone || entries[0].Incarnation == "" {
		t.Fatalf("journal = %+v, want one add done under the session's incarnation", entries)
	}
}

func argvLines(runs []string) []string {
	var argv []string
	for _, line := range runs {
		if !strings.HasPrefix(line, "RCLONE_") {
			argv = append(argv, line)
		}
	}
	return argv
}

func TestACancelledSignInKillsRcloneAndLeavesNoRemote(t *testing.T) {
	rig := newDriveAddRig(t)
	signIn := rig.fake.HoldSignIns(t)
	ctx, hangUp := context.WithCancel(t.Context())
	done := rig.callAsync(ctx, t, "drive", "add", "box", "--kind", "gdrive")
	rig.allowOnly(t, "drive add box --kind gdrive")
	waitFor(t, "the sign in", signIn.Started)

	hangUp()
	if call := <-done; call.err == nil {
		t.Fatal("a cancelled sign in reported success")
	}
	waitFor(t, "the failed add in the journal", func() bool {
		entries := rig.journal(t)
		return len(entries) == 1 && entries[0].Op == drives.OpAdd && entries[0].Outcome == drives.OutcomeFailed
	})
	signIn.Complete(t)
	time.Sleep(300 * time.Millisecond)
	if signIn.Finished() {
		t.Fatal("rclone authorize outlived the cancel")
	}
	rig.noDrive(t, "box")
	if runs := strings.Join(argvLines(rig.fake.Runs(t)), "\n"); strings.Contains(runs, "config create") {
		t.Fatalf("a cancelled sign in wrote to the configuration: %q", runs)
	}
}

func TestADriveLsRunsWhileASignInWaits(t *testing.T) {
	rig := newDriveRig(t, drives.Drive{Name: "existing", Kind: drives.KindGoogleDrive, Default: drives.AccessRead})
	rig.fake.Put(t, "existing", "a.md", "x")
	signIn := rig.fake.HoldSignIns(t)
	done := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "dropbox")
	rig.allowOnly(t, "drive add box --kind dropbox")
	waitFor(t, "the sign in", signIn.Started)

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
	signIn.Complete(t)
	if call := <-done; call.err != nil {
		t.Fatalf("the sign in failed: %v", call.err)
	}
}

func TestASignInNeverOverwritesARemoteAddedWhileItWaited(t *testing.T) {
	rig := newDriveAddRig(t)
	signIn := rig.fake.HoldSignIns(t)
	done := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "dropbox")
	rig.allowOnly(t, "drive add box --kind dropbox")
	waitFor(t, "the sign in", signIn.Started)
	theirs := "[box]\ntype = dropbox\ntoken = {\"access_token\":\"theirs\"}\n"
	if err := os.WriteFile(rig.catalog.RcloneConfig(), []byte(theirs), 0o600); err != nil {
		t.Fatal(err)
	}

	signIn.Complete(t)
	if call := <-done; call.err == nil || !strings.Contains(call.err.Error(), drives.ErrRemoteExists.Error()) {
		t.Fatalf("the sign in = %q, %v, want it refused on the name taken meanwhile", call.out, call.err)
	}
	config, err := os.ReadFile(rig.catalog.RcloneConfig())
	if err != nil || string(config) != theirs {
		t.Fatalf("the configuration = %q, %v, want the other remote untouched", config, err)
	}
	if runs := strings.Join(argvLines(rig.fake.Runs(t)), "\n"); strings.Contains(runs, "config create") || strings.Contains(runs, "config delete") {
		t.Fatalf("the sign in touched the configuration: %q", runs)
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
	if strings.Contains(watched, "53682") || !strings.Contains(watched, "drive add box") {
		t.Fatalf("session watch as the session = %q, want the add announced and never the link", watched)
	}
	transcript := state.ReadTranscript(state.TranscriptPath(rig.partDir, "s1"), 0)
	if raw, err := json.Marshal(transcript); err != nil || strings.Contains(string(raw), "53682") {
		t.Fatalf("the transcript that session log and session history read holds the link: %s, %v", raw, err)
	}
	for _, line := range followedLines(t, received) {
		var event wireEvent
		if err := json.Unmarshal([]byte(line), &event); err != nil || event.Seq == 0 || strings.Contains(event.Text, "53682") {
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

func TestASecondSignInIsRefusedWhileOneWaits(t *testing.T) {
	rig := newDriveAddRig(t)
	signIn := rig.fake.HoldSignIns(t)
	first := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "dropbox")
	rig.allowOnly(t, "drive add box --kind dropbox")
	waitFor(t, "the first sign in", signIn.Started)

	second := rig.callAsync(t.Context(), t, "drive", "add", "work", "--kind", "onedrive")
	rig.allowOnly(t, "drive add work --kind onedrive")
	if call := <-second; call.err == nil || !strings.Contains(call.err.Error(), "another drive sign in") {
		t.Fatalf("second sign in = %q, %v, want it refused while the first waits", call.out, call.err)
	}
	signIn.Complete(t)
	if call := <-first; call.err != nil {
		t.Fatalf("the first sign in failed: %v", call.err)
	}
	rig.noDrive(t, "work")
}

func TestASecretLookingDriveAddParameterIsRefusedBeforeAnyQuestion(t *testing.T) {
	rig := newDriveAddRig(t)
	for _, argv := range [][]string{
		{"drive", "add", "bucket", "--kind", "s3", "--access-key", "AKID", "--secret-access-key", "hunter2"},
		{"drive", "add", "pd", "--kind", "proton", "--username", "alice", "--password=hunter2"},
		{"drive", "add", "pd", "--kind", "proton", "--username", "alice", "--2fa", "hunter2"},
		{"drive", "add", "box", "--kind", "dropbox", "--token", "hunter2"},
	} {
		rig.refusedWithoutAQuestion(t, argv...)
	}
	for _, notice := range rig.events.all() {
		if strings.Contains(notice, "hunter2") {
			t.Fatalf("a secret reached the gateways: %q", notice)
		}
	}
	if runs := rig.fake.Runs(t); len(runs) != 0 {
		t.Fatalf("rclone ran: %q", runs)
	}
}

func TestATypedSecretDriveFromASessionPostsTheCommandAndCreatesNothing(t *testing.T) {
	rig := newDriveAddRig(t)
	cases := []struct {
		argv    []string
		command string
	}{
		{
			argv:    []string{"drive", "add", "backups", "--kind", "s3", "--access-key", "AKID", "--region", "eu-west-3", "--folders", "my-bucket/herrscher"},
			command: "herrscher drive add backups --kind s3 --folders my-bucket/herrscher --access-key AKID --region eu-west-3",
		},
		{
			argv:    []string{"drive", "add", "rapports", "--kind", "s3", "--access-key", "AKID", "--folders", "Données/Mon Drive/Rapports 2025,l'équipe $HOME"},
			command: "herrscher drive add rapports --kind s3 --folders 'Données/Mon Drive/Rapports 2025,l'\\''équipe $HOME' --access-key AKID",
		},
		{
			argv:    []string{"drive", "add", "assets", "--kind", "r2", "--account", "acct", "--access-key", "AKID", "--agents", "read"},
			command: "herrscher drive add assets --kind r2 --agents read --access-key AKID --account acct",
		},
		{
			argv:    []string{"drive", "add", "pd", "--kind", "proton", "--username", "alice@proton.me"},
			command: "herrscher drive add pd --kind proton --username 'alice@proton.me'",
		},
	}
	for _, tc := range cases {
		done := rig.callAsync(t.Context(), t, tc.argv...)
		rig.allowOnly(t, verbSubject(tc.argv))
		call := <-done
		if call.err != nil {
			t.Fatalf("%v: %v", tc.argv, call.err)
		}
		if !strings.Contains(call.out, "operator") {
			t.Fatalf("%v: result = %q, want the agent told the operator was asked", tc.argv, call.out)
		}
		if !strings.Contains(strings.Join(rig.events.all(), "\n"), "```\n"+tc.command+"\n```") {
			t.Fatalf("%v: notices = %q, want the command %s", tc.argv, rig.events.all(), tc.command)
		}
		rig.noDrive(t, tc.argv[2])
	}
	if runs := rig.fake.Runs(t); len(runs) != 0 {
		t.Fatalf("rclone ran: %q", runs)
	}
	entries := rig.journal(t)
	if len(entries) != len(cases) {
		t.Fatalf("journal = %+v, want one requested add per case", entries)
	}
	for _, entry := range entries {
		if entry.Op != drives.OpAdd || entry.Outcome != drives.OutcomeRequested || entry.Incarnation == "" {
			t.Fatalf("journal entry = %+v, want a requested add under the session's incarnation", entry)
		}
	}
}

func TestAHostileDriveAddValueIsRefusedBeforeAnyQuestion(t *testing.T) {
	rig := newDriveAddRig(t)
	for _, hostile := range []string{"x`; touch PWNED; #", "x'; touch PWNED; #", `x"y`, `x\y`, "x$(id)", "x y", "x;y", "x\ny", "x\ty", "x|y", "x&y", "x>y"} {
		rig.refusedWithoutAQuestion(t, "drive", "add", "backups", "--kind", "s3", "--access-key", "AKID", "--region", hostile)
		rig.refusedWithoutAQuestion(t, "drive", "add", "pd", "--kind", "proton", "--username", hostile)
	}
	for _, hostile := range []string{"x`; touch PWNED; #", "x\ny", "x\ty", "x\u202ey", "x\u200by", "a/../b"} {
		rig.refusedWithoutAQuestion(t, "drive", "add", "backups", "--kind", "s3", "--access-key", "AKID", "--folders", "bucket/"+hostile)
	}
	for _, notice := range rig.events.all() {
		if strings.Contains(notice, "PWNED") {
			t.Fatalf("a hostile value reached the gateways: %q", notice)
		}
	}
}

func TestASignInIsRefusedWhenNoGatewayKeepsTheLinkFromTheSession(t *testing.T) {
	rig := newDriveAddRig(t)
	plain := &plainGateway{}
	rig.sessions.register("s1", newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: contracts.Degrade(plain)}}, nil, nil, io.Discard))
	rig.fake.HoldSignIns(t)

	out, err := rig.dispatch(t, "drive", "add", "box", "--kind", "dropbox")
	if err == nil || !strings.Contains(err.Error(), "nowhere safe") {
		t.Fatalf("drive add = %q, %v, want a refusal naming why the link cannot be sent", out, err)
	}
	if pending := pendingApprovals(rig.approvals); len(pending) != 0 {
		t.Fatalf("the operator was asked about a sign in whose link could not be sent: %+v", pending)
	}
	if runs := rig.fake.Runs(t); len(runs) != 0 {
		t.Fatalf("rclone ran: %q", runs)
	}
	if got := strings.Join(plain.received(), "\n"); strings.Contains(got, "53682") {
		t.Fatalf("the link reached a gateway that cannot keep it from the session: %q", got)
	}
}

func TestATelegramOnlySessionMayAskForASignIn(t *testing.T) {
	rig := newDriveAddRig(t)
	rig.sessions.register("s1", newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: contracts.Degrade(&telegram.Gateway{})}}, nil, nil, io.Discard))

	done := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "dropbox")
	pending := onlyPending(t, rig.approvals)
	if pending.Subject != "drive add box --kind dropbox" {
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
	if plain := strings.Join(rig.gateway.plainGateway.received(), "\n"); strings.Contains(plain, "53682") {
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

func TestAPendingLinkIsInTheLedgerUntilItIsWithdrawn(t *testing.T) {
	rig := newDriveAddRig(t)
	signIn := rig.fake.HoldSignIns(t)
	done := rig.callAsync(t.Context(), t, "drive", "add", "box", "--kind", "dropbox")
	rig.allowOnly(t, "drive add box --kind dropbox")
	waitFor(t, "the sign in", signIn.Started)
	ledger := newOperatorPostLedger(rig.partDir)
	waitFor(t, "the link in the ledger", func() bool {
		records, err := ledger.load()
		return err == nil && len(records) == 1 && records[0] == operatorPostRecord{Gateway: "chat", Conversation: "", Message: "private-1"}
	})

	signIn.Complete(t)
	if call := <-done; call.err != nil {
		t.Fatalf("the sign in failed: %v", call.err)
	}
	if _, err := os.Stat(ledger.path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the ledger outlived the withdrawal: %v", err)
	}
}

func TestAStartWithdrawsTheLinksAStoppedDaemonLeft(t *testing.T) {
	partDir := t.TempDir()
	ledger := newOperatorPostLedger(partDir)
	left := operatorPostRecord{Gateway: "chat", Conversation: "c1", Message: "private-7"}
	stuck := operatorPostRecord{Gateway: "chat", Conversation: "c1", Message: "private-8"}
	if err := ledger.save([]operatorPostRecord{left, stuck}); err != nil {
		t.Fatal(err)
	}
	gateway := &operatorGateway{}
	refusing := &refusingOperatorGateway{operatorGateway: gateway, stuck: contracts.MessageID(stuck.Message)}

	ledger.withdrawLeft(t.Context(), []Deps{{Gateway: contracts.Degrade(refusing)}})

	_, withdrawn := gateway.operatorPosts()
	if !slices.Contains(withdrawn, contracts.MessageID(left.Message)) {
		t.Fatalf("withdrawn = %v, want the link the stopped daemon left", withdrawn)
	}
	records, err := ledger.load()
	if err != nil || len(records) != 1 || records[0] != stuck {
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

	ledger.add([]operatorPost{{conv: contracts.Conversation{Gateway: "chat", ID: "c1"}, id: "private-9"}})

	records, err := ledger.load()
	if err != nil || len(records) != 1 || records[0] != (operatorPostRecord{Gateway: "chat", Conversation: "c1", Message: "private-9"}) {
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
