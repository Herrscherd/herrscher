//go:build !windows

package host

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/drives"
	"github.com/Herrscherd/herrscher/core/drives/drivestest"
	"github.com/Herrscherd/herrscher/core/internal/approval"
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
	for _, notice := range rig.events.all() {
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
	sent := 0
	for _, notice := range rig.events.all() {
		if strings.Contains(notice, fakeSignInLink) {
			sent++
			if !strings.Contains(notice, "ssh -L 53682:127.0.0.1:53682") {
				t.Fatalf("the link notice does not say how to reach the callback: %q", notice)
			}
		}
	}
	if sent != 1 {
		t.Fatalf("notices = %q, want the link sent once to the session's gateways", rig.events.all())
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
		"argv":    strings.Join(rig.fake.Runs(t), "\n"),
		"notices": strings.Join(rig.events.all(), "\n"),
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

func TestACancelledSignInKillsRcloneAndLeavesNoRemote(t *testing.T) {
	rig := newDriveAddRig(t)
	signIn := rig.fake.HoldSignIns(t)
	ctx, hangUp := context.WithCancel(t.Context())
	done := rig.callAsync(ctx, t, "drive", "add", "box", "--kind", "gdrive")
	rig.allowOnly(t, "drive add box --kind gdrive")
	waitFor(t, "the sign in", signIn.Started)
	held, err := rig.catalog.HasRemote(mustDriveName(t, "box"))
	if err != nil || !held {
		t.Fatalf("the waiting sign in wrote no remote yet: %v, %v", held, err)
	}

	hangUp()
	if call := <-done; call.err == nil {
		t.Fatal("a cancelled sign in reported success")
	}
	waitFor(t, "the removal of the half written remote", func() bool {
		taken, readErr := rig.catalog.HasRemote(mustDriveName(t, "box"))
		return readErr == nil && !taken
	})
	signIn.Complete(t)
	time.Sleep(300 * time.Millisecond)
	config, err := os.ReadFile(rig.catalog.RcloneConfig())
	if err != nil || strings.Contains(string(config), drivestest.SignInProof) {
		t.Fatalf("rclone outlived the cancel and wrote its token: %q, %v", config, err)
	}
	rig.noDrive(t, "box")
	waitFor(t, "the failed add in the journal", func() bool {
		entries := rig.journal(t)
		return len(entries) == 1 && entries[0].Op == drives.OpAdd && entries[0].Outcome == drives.OutcomeFailed
	})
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
			argv:    []string{"drive", "add", "backups", "--kind", "s3", "--access-key", "AKID", "--region", "eu;touch${IFS}x", "--folders", "my-bucket/herrscher"},
			command: "herrscher drive add backups --kind s3 --folders my-bucket/herrscher --access-key AKID --region 'eu;touch${IFS}x'",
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
		if !strings.Contains(strings.Join(rig.events.all(), "\n"), "`"+tc.command+"`") {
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
