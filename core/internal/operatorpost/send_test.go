package operatorpost_test

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
	"github.com/Herrscherd/herrscher/core/internal/quiet"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

func TestAPrivatePostIsNotedUntilItIsWithdrawn(t *testing.T) {
	dir := t.TempDir()
	operator, hall := &desk{}, &lobby{}
	withdraw, landed, err := ledgerIn(dir, discard()).SendPrivately(t.Context(), audienceOf(operator, hall), signInNotice(), turnInterrupted("wait-1"))
	if err != nil || !landed {
		t.Fatalf("SendPrivately: landed %v, err %v", landed, err)
	}
	if left := noted(t, dir); len(left) != 1 || left[0].Message != "message-1" || left[0].Gateway != "chat" {
		t.Fatalf("ledger = %+v, want the message of the operator alone", left)
	}
	if len(hall.said) != 0 {
		t.Fatalf("a gateway that cannot post for the operator alone received %v", hall.said)
	}
	if !withdraw(t.Context()) || !slices.Equal(operator.withdrawn, []contracts.MessageID{"message-1"}) {
		t.Fatalf("withdrawn = %v, want the post withdrawn", operator.withdrawn)
	}
	if left := noted(t, dir); len(left) != 0 {
		t.Fatalf("ledger = %+v, want nothing left", left)
	}
}

func TestAPostReturnedWithAnErrorIsUnconfirmedAndStillWithdrawable(t *testing.T) {
	operator := &desk{postError: errRefused}
	withdraw, landed, err := ledgerIn(t.TempDir(), discard()).SendPrivately(t.Context(), audienceOf(operator), signInNotice(), operatorpost.Wait{})
	if landed || !errors.Is(err, operatorpost.ErrLinkUnconfirmed) {
		t.Fatalf("landed %v, err %v, want the post unconfirmed", landed, err)
	}
	if !withdraw(t.Context()) || !slices.Equal(operator.withdrawn, []contracts.MessageID{"message-1"}) {
		t.Fatalf("withdrawn = %v, want the unconfirmed post withdrawn", operator.withdrawn)
	}
}

func TestAPostReturnedWithAnErrorIsWithdrawnAtTheNextStart(t *testing.T) {
	dir := t.TempDir()
	operator := &desk{postError: errRefused}
	if _, _, err := ledgerIn(dir, discard()).SendPrivately(t.Context(), audienceOf(operator), signInNotice(), operatorpost.Wait{}); !errors.Is(err, operatorpost.ErrLinkUnconfirmed) {
		t.Fatalf("SendPrivately = %v, want ErrLinkUnconfirmed", err)
	}
	restart(t, dir, operator)
	if !slices.Equal(operator.withdrawn, []contracts.MessageID{"message-1"}) {
		t.Fatalf("withdrawn = %v after the restart, want the unconfirmed post", operator.withdrawn)
	}
}

func TestARefusedWithdrawalOfAResumedWaitIsRetriedWithoutSayingItWasAbandoned(t *testing.T) {
	dir := t.TempDir()
	operator := &desk{refusals: 1 << 20}
	withdraw, _, err := ledgerIn(dir, discard()).SendPrivately(t.Context(), audienceOf(operator), signInNotice(), turnInterrupted("wait-1"))
	if err != nil {
		t.Fatalf("SendPrivately: %v", err)
	}
	if withdraw(t.Context()) {
		t.Fatal("the post was reported withdrawn although the platform refused")
	}
	operator.refusals = 0
	restart(t, dir, operator)
	if operator.timesAbandoned() != 0 || len(operator.withdrawn) != 1 {
		t.Fatalf("said %v, withdrawn %v, want the post withdrawn in silence", operator.said, operator.withdrawn)
	}
}

func TestTheQuietHoursHoldAPrivatePostAndLeaveNoTrace(t *testing.T) {
	dir := t.TempDir()
	operator := &desk{}
	audience := audienceOf(operator)
	audience.Quiet = alwaysQuiet()
	_, landed, err := ledgerIn(dir, discard()).SendPrivately(t.Context(), audience, contracts.Notice{Code: contracts.CodeConnectorNotice}, operatorpost.Wait{})
	if landed || !errors.Is(err, quiet.ErrHeld) || len(operator.said) != 0 {
		t.Fatalf("landed %v, err %v, said %v, want the post held", landed, err, operator.said)
	}
	if left := noted(t, dir); len(left) != 0 {
		t.Fatalf("ledger = %+v, want nothing noted for a held post", left)
	}
}

func TestAPostTheLedgerCannotNoteIsSentReportedAndWithdrawn(t *testing.T) {
	broken := false
	path := ledgerPath(t.TempDir())
	ledger := operatorpost.NewLedger(operatorpost.Needs{Path: path, Aside: path + ".aside", Log: discard(), Write: func(target string, raw []byte, mode os.FileMode) error {
		if broken {
			return errRefused
		}
		broken = true
		return atomicfile.Write(target, raw, mode)
	}})
	operator := &desk{}
	withdraw, landed, err := ledger.SendPrivately(t.Context(), audienceOf(operator), signInNotice(), operatorpost.Wait{})
	if !landed || !errors.Is(err, operatorpost.ErrLinkUnrecorded) {
		t.Fatalf("landed %v, err %v, want a sent post reported unrecorded", landed, err)
	}
	if !withdraw(t.Context()) {
		t.Fatal("the unrecorded post was not withdrawn")
	}
}

func TestOnlyTheVisibleRemindersAreNoted(t *testing.T) {
	dir := t.TempDir()
	operator := &desk{refusals: 1 << 20}
	ledger := ledgerIn(dir, discard()).VisibleOnly(operatorpost.Reminder{Instance: "box", NoticeID: "due"})
	withdraw, _, err := ledger.SendPrivately(t.Context(), audienceOf(operator), signInNotice(), operatorpost.Wait{})
	if err != nil {
		t.Fatalf("SendPrivately: %v", err)
	}
	if left := noted(t, dir); len(left) != 0 {
		t.Fatalf("ledger = %+v, want a landed reminder not noted", left)
	}
	withdraw(t.Context())
	if left := noted(t, dir); len(left) != 1 || left[0].Instance != "box" || left[0].NoticeID != "due" {
		t.Fatalf("ledger = %+v, want the reminder that stays visible", left)
	}
}

func TestARecordedNoticeIsNotedForEveryRoomUntilItsWaitEnds(t *testing.T) {
	dir := t.TempDir()
	hall := &lobby{}
	forget, err := ledgerIn(dir, discard()).SendRecorded(t.Context(), audienceOf(hall), signInNotice(), turnInterrupted("wait-1"), time.Minute)
	if err != nil {
		t.Fatalf("SendRecorded: %v", err)
	}
	if left := noted(t, dir); len(left) != 1 || left[0].Gateway != "lobby" {
		t.Fatalf("ledger = %+v, want the notice noted while the wait lasts", left)
	}
	forget(t.Context())
	restart(t, dir, hall)
	if left := noted(t, dir); len(left) != 0 || hall.timesAbandoned() != 0 || len(hall.said) != 1 {
		t.Fatalf("ledger = %+v, said %v, want an ended wait forgotten and never abandoned", left, hall.said)
	}
}

func TestTheQuietHoursHoldARecordedNotice(t *testing.T) {
	dir := t.TempDir()
	hall := &lobby{}
	audience := audienceOf(hall)
	audience.Quiet = alwaysQuiet()
	forget, err := ledgerIn(dir, discard()).SendRecorded(t.Context(), audience, contracts.Notice{Code: contracts.CodeTurnInterrupted}, turnInterrupted("wait-1"), time.Minute)
	if err != nil {
		t.Fatalf("SendRecorded: %v", err)
	}
	forget(t.Context())
	if left := noted(t, dir); len(left) != 0 || len(hall.said) != 0 {
		t.Fatalf("ledger = %+v, said %v, want the notice held", left, hall.said)
	}
}

func TestALedgerWithAnEntryWithoutATokenIsRefusedAndKeptAsItIs(t *testing.T) {
	dir := t.TempDir()
	raw := []byte(`[{"gateway":"chat","conversation":"c1","message":"private-5"}]`)
	if err := os.WriteFile(ledgerPath(dir), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	ledger := ledgerIn(dir, discard())
	operator := &desk{}
	if err := ledger.Verify(); !errors.Is(err, operatorpost.ErrEntryWithoutToken) {
		t.Fatalf("Verify = %v, want ErrEntryWithoutToken", err)
	}
	if _, landed, err := ledger.SendPrivately(t.Context(), audienceOf(operator), signInNotice(), operatorpost.Wait{}); landed || err != nil || len(operator.said) != 0 {
		t.Fatalf("landed %v, err %v, said %v, want nothing sent", landed, err, operator.said)
	}
	if _, err := ledger.SendRecorded(t.Context(), audienceOf(operator), signInNotice(), turnInterrupted("wait-1"), time.Minute); !errors.Is(err, operatorpost.ErrEntryWithoutToken) {
		t.Fatalf("SendRecorded = %v, want ErrEntryWithoutToken", err)
	}
	if _, err := ledger.WithdrawLeft(t.Context(), operatorpost.Restart{}); !errors.Is(err, operatorpost.ErrEntryWithoutToken) {
		t.Fatalf("WithdrawLeft = %v, want ErrEntryWithoutToken", err)
	}
	if got, err := os.ReadFile(ledgerPath(dir)); err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("the ledger after the refusals = %q, %v, want it kept as it was", got, err)
	}
}

func TestACorruptLedgerIsSetAsideAndTheNextPostIsStillNoted(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(ledgerPath(dir), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, landed, err := ledgerIn(dir, discard()).SendPrivately(t.Context(), audienceOf(&desk{}), signInNotice(), operatorpost.Wait{}); err != nil || !landed {
		t.Fatalf("SendPrivately: landed %v, err %v", landed, err)
	}
	if left := noted(t, dir); len(left) != 1 || left[0].Message != "message-1" {
		t.Fatalf("ledger = %+v, want a fresh ledger holding the new post", left)
	}
	if raw, err := os.ReadFile(ledgerPath(dir) + ".aside"); err != nil || string(raw) != "{not json" {
		t.Fatalf("the ledger set aside = %q, %v, want its bytes kept", raw, err)
	}
}

func TestANilLedgerSendsWithoutNoting(t *testing.T) {
	var ledger *operatorpost.Ledger
	operator := &desk{}
	withdraw, landed, err := ledger.SendPrivately(t.Context(), audienceOf(operator), signInNotice(), operatorpost.Wait{})
	if err != nil || !landed || !withdraw(t.Context()) {
		t.Fatalf("landed %v, err %v, want the post sent and withdrawn", landed, err)
	}
	if kept, err := ledger.WithdrawLeft(t.Context(), operatorpost.Restart{}); err != nil || kept != nil {
		t.Fatalf("WithdrawLeft = %v, %v, want nothing", kept, err)
	}
}
