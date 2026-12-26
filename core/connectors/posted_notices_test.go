package connectors

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

const noticeRounds = 3

type noticeRig struct {
	catalog  Catalog
	fake     *connectorstest.Fake
	returned []contracts.OperatorNotice
	refusal  error
	acks     [][]string
	posts    []contracts.OperatorNotice
	deliver  func() bool
}

func newNoticeRig(t *testing.T, returned ...contracts.OperatorNotice) *noticeRig {
	t.Helper()
	rig := &noticeRig{
		catalog:  Open(t.TempDir(), testFamily),
		fake:     connectorstest.New(t, testFamily),
		returned: returned,
		deliver:  func() bool { return true },
	}
	rig.fake.SetNotify(syncPeriod, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) ([]contracts.OperatorNotice, error) {
		return rig.returned, nil
	})
	rig.fake.SetAcknowledge(func(_ context.Context, _ contracts.ConnectorConfig, _ contracts.ConnectorSecrets, ids []string) error {
		rig.acks = append(rig.acks, ids)
		if rig.refusal == nil {
			rig.returned = nil
		}
		return rig.refusal
	})
	if err := rig.catalog.Add(t.Context(), Instance{Name: "gdrive", Kind: connectorstest.KindKeyed}, map[string]string{"secret": testSecret}, "secret"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	return rig
}

func (r *noticeRig) ledger() string { return filepath.Join(r.catalog.Dir(), postedNoticesFile) }

func (r *noticeRig) startAndStop(t *testing.T) []error {
	t.Helper()
	r.posts, r.acks = nil, nil
	var warned []error
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		service := NewService(r.catalog, r.fake.Connector())
		go service.RunNotifies(ctx, func(_ string, notice contracts.OperatorNotice) bool {
			r.posts = append(r.posts, notice)
			return r.deliver()
		}, func(_ string, err error) { warned = append(warned, err) })
		time.Sleep(noticeRounds*syncPeriod - syncPeriod/2)
		stop()
		synctest.Wait()
	})
	return warned
}

func TestAPostedNoticeIsAcknowledgedAfterARestartWithoutBeingPostedAgain(t *testing.T) {
	rig := newNoticeRig(t, contracts.OperatorNotice{ID: "reminder-1", Key: "fake.notice.due"})
	rig.refusal = errors.New("the agenda cannot write its state")
	rig.startAndStop(t)
	if len(rig.posts) != 1 {
		t.Fatalf("posted %v before the restart, want one notice", rig.posts)
	}

	rig.refusal = nil
	if warned := rig.startAndStop(t); len(warned) != 0 {
		t.Fatalf("warned %v after the restart, want nothing", warned)
	}
	if len(rig.posts) != 0 {
		t.Fatalf("posted %v again after the restart, want nothing", rig.posts)
	}
	if len(rig.acks) != 1 || !slices.Equal(rig.acks[0], []string{"reminder-1"}) {
		t.Fatalf("acknowledged %v after the restart, want reminder-1 once", rig.acks)
	}

	rig.startAndStop(t)
	if len(rig.acks) != 0 {
		t.Fatalf("acknowledged %v at the start after the acknowledgement, want nothing", rig.acks)
	}
}

func TestAWithdrawalIsDeliveredWhenOnlyTheAnswerToTheEarlierAcknowledgementWasLost(t *testing.T) {
	rig := newNoticeRig(t, contracts.OperatorNotice{ID: "meeting-1", Key: "fake.notice.due"})
	rig.refusal = errors.New("the answer was lost")
	rig.startAndStop(t)

	withdrawal := contracts.OperatorNotice{ID: "meeting-1", Key: "fake.notice.due", Withdraw: true}
	rig.returned, rig.refusal = []contracts.OperatorNotice{withdrawal}, nil
	rig.deliver = func() bool { return false }
	rig.startAndStop(t)
	if len(rig.posts) != noticeRounds || !rig.posts[0].Withdraw {
		t.Fatalf("delivered %v, want the withdrawal at each round", rig.posts)
	}
	if len(rig.acks) != 0 {
		t.Fatalf("acknowledged %v while the withdrawal is refused, want nothing", rig.acks)
	}

	rig.deliver = func() bool { return true }
	rig.startAndStop(t)
	if len(rig.posts) != 1 || len(rig.acks) != 1 {
		t.Fatalf("delivered %v and acknowledged %v, want the withdrawal once", rig.posts, rig.acks)
	}
}

func TestNothingIsPostedWhileTheLedgerOfPostedNoticesCannotBeRead(t *testing.T) {
	rig := newNoticeRig(t, contracts.OperatorNotice{ID: "reminder-1", Key: "fake.notice.due"})
	if err := os.WriteFile(rig.ledger(), []byte("{"), fileMode); err != nil {
		t.Fatal(err)
	}
	warned := rig.startAndStop(t)
	if len(rig.posts) != 0 {
		t.Fatalf("posted %v without knowing what was posted before, want nothing", rig.posts)
	}
	if len(warned) != noticeRounds || !errors.Is(warned[0], errPostedNoticesRead) {
		t.Fatalf("warned %v, want the unreadable ledger at each round", warned)
	}
}

func TestALedgerOfPostedNoticesThatCannotBeWrittenIsWrittenAtTheNextRound(t *testing.T) {
	rig := newNoticeRig(t, contracts.OperatorNotice{ID: "reminder-1", Key: "fake.notice.due"})
	rig.refusal = errors.New("the agenda cannot write its state")
	rig.deliver = func() bool {
		if err := os.MkdirAll(filepath.Join(rig.ledger(), "obstacle"), dirMode); err != nil {
			t.Error(err)
		}
		return true
	}
	rig.fake.SetNotify(syncPeriod, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) ([]contracts.OperatorNotice, error) {
		if info, err := os.Stat(rig.ledger()); err == nil && info.IsDir() {
			if err := os.RemoveAll(rig.ledger()); err != nil {
				t.Error(err)
			}
		}
		return rig.returned, nil
	})
	warned := rig.startAndStop(t)
	if len(rig.posts) != 1 {
		t.Fatalf("posted %v, want the notice once although the ledger is not written", rig.posts)
	}
	unwritten := 0
	for _, err := range warned {
		if errors.Is(err, errPostedNoticesWrite) {
			unwritten++
		}
	}
	if unwritten != 1 || !errors.Is(warned[0], errPostedNoticesWrite) {
		t.Fatalf("warned %v, want the unwritten ledger at the first round only", warned)
	}
	rig.startAndStop(t)
	if len(rig.posts) != 0 {
		t.Fatalf("posted %v again after the restart, want nothing", rig.posts)
	}
}

func TestAPostedNoticeIsOnDiskBeforeItsAcknowledgement(t *testing.T) {
	rig := newNoticeRig(t, contracts.OperatorNotice{ID: "reminder-1", Key: "fake.notice.due"})
	var held []string
	rig.fake.SetAcknowledge(func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets, []string) error {
		stored := newPostedNotices(rig.catalog.Dir())
		if err := stored.load(); err != nil {
			t.Error(err)
			return nil
		}
		held = stored.pendingIDs("gdrive")
		rig.returned = nil
		return nil
	})
	rig.startAndStop(t)
	if !slices.Equal(held, []string{"reminder-1"}) {
		t.Fatalf("the ledger held %v when the notice was acknowledged, want reminder-1", held)
	}
}

func TestARoundThatChangesNothingDoesNotWriteTheLedgerOfPostedNotices(t *testing.T) {
	rig := newNoticeRig(t, contracts.OperatorNotice{ID: "reminder-1", Key: "fake.notice.due"})
	rig.fake.SetAcknowledge(func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets, []string) error {
		if len(rig.posts) == 1 {
			if err := os.Remove(rig.ledger()); err != nil && !errors.Is(err, fs.ErrNotExist) {
				t.Error(err)
			}
		}
		return errors.New("the agenda cannot write its state")
	})
	rig.startAndStop(t)
	if _, err := os.Stat(rig.ledger()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("stat of the ledger = %v, want it left alone by the rounds that changed nothing", err)
	}
}

func TestARemovalIsRefusedBeforeTheConnectorForgetsWhenTheLedgerOfPostedNoticesCannotBeRead(t *testing.T) {
	forgotten := 0
	service, catalog := forgetService(t, func(context.Context, contracts.ConnectorConfig) error {
		forgotten++
		return nil
	})
	ledger := filepath.Join(catalog.Dir(), postedNoticesFile)
	if err := os.WriteFile(ledger, []byte("{"), fileMode); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Remove(t.Context(), "gdrive"); !errors.Is(err, errPostedNoticesRead) || errors.Is(err, ErrRemoveAgain) {
		t.Fatalf("Remove = %v, want the unreadable ledger alone", err)
	}
	if forgotten != 0 {
		t.Fatal("the connector forgot the instance although the removal was refused")
	}
	if err := os.Remove(ledger); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Remove(t.Context(), "gdrive"); err != nil {
		t.Fatalf("Remove once the ledger is gone: %v", err)
	}
	if _, err := catalog.Find("gdrive"); err == nil || forgotten != 1 {
		t.Fatalf("Find = %v after %d forgets, want the instance removed once", err, forgotten)
	}
}

func TestARemovalErasesOnlyThePostedNoticesOfItsInstance(t *testing.T) {
	service, catalog := forgetService(t, func(context.Context, contracts.ConnectorConfig) error { return nil })
	before := newPostedNotices(catalog.Dir())
	if err := before.load(); err != nil {
		t.Fatal(err)
	}
	notice := contracts.OperatorNotice{ID: "reminder-1", Key: "fake.notice.due"}
	before.add("gdrive", notice)
	before.add("other", notice)
	if err := before.save(); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Remove(t.Context(), "gdrive"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	after := newPostedNotices(catalog.Dir())
	if err := after.load(); err != nil {
		t.Fatal(err)
	}
	if after.has("gdrive", notice) || !after.has("other", notice) {
		t.Fatalf("the ledger holds %v after the removal, want only the notice of the other instance", after.pending)
	}
}
