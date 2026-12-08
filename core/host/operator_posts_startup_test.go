//go:build !windows

package host

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestAReservationMadeDuringAStartupWithdrawalSurvivesIt(t *testing.T) {
	dir := t.TempDir()
	ledger := newOperatorPostLedger(dir)
	if err := ledger.save([]operatorPostRecord{
		{Gateway: "chat", Conversation: "room", Token: "t-startup"},
		{Gateway: "chat", Conversation: "other", Message: "m-1", Token: "t-posted"},
	}); err != nil {
		t.Fatalf("save: %v", err)
	}
	entered := make(chan struct{})
	release := make(chan struct{})
	releaseOnce := sync.OnceFunc(func() { close(release) })
	t.Cleanup(releaseOnce)
	var once sync.Once
	gateway := &operatorGateway{}
	gateway.beforeWithdraw = func() {
		once.Do(func() { close(entered) })
		<-release
	}
	done := make(chan struct{})
	go func() {
		if _, err := ledger.withdrawLeft(context.Background(), []Deps{{Gateway: gateway}}, nil); err != nil {
			t.Errorf("withdrawLeft: %v", err)
		}
		close(done)
	}()
	<-entered

	reserved := make(chan []operatorPostRecord, 1)
	go func() {
		mark, err := ledger.reserve([]operatorPostRecord{{Gateway: "chat", Conversation: "room"}})
		if err != nil {
			t.Errorf("reserve: %v", err)
		}
		reserved <- mark
	}()
	var mark []operatorPostRecord
	select {
	case mark = <-reserved:
	case <-time.After(5 * time.Second):
		t.Fatal("a reservation waited for the startup withdrawal: the ledger is held over the network")
	}
	releaseOnce()
	<-done

	records, err := ledger.load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(records) != 1 || records[0].Token != mark[0].Token || records[0].Conversation != "room" {
		t.Fatalf("records after the startup withdrawal = %+v, want only the concurrent reservation %v", records, mark)
	}
}
