package eventsocket

import (
	"net"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func TestALateCursorForARemovedSubscriberIsIgnored(t *testing.T) {
	server, client := net.Pipe()
	t.Cleanup(func() {
		obs.LogCleanup(server.Close())
		obs.LogCleanup(client.Close())
	})
	sub := &subscriber{conn: server, ch: make(chan []byte, subscriberBuffer)}
	es := socketFrom(journalBase)
	es.subs[sub] = struct{}{}
	es.remove(sub)
	es.flagDropped(sub)
	if sub.dropped.Load() {
		t.Fatal("a removed subscriber was flagged as dropped")
	}
}

func TestALateCursorReadAfterRemovalDoesNotPanic(t *testing.T) {
	server, client := net.Pipe()
	t.Cleanup(func() { obs.LogCleanup(server.Close()) })
	sub := &subscriber{conn: server, ch: make(chan []byte, subscriberBuffer)}
	es := socketFrom(journalBase)
	es.subs[sub] = struct{}{}
	hungUp := make(chan struct{})
	go es.watchInbound(sub, es.journal.Current(), true, func() { close(hungUp) })
	es.remove(sub)
	obs.LogCleanup(client.SetWriteDeadline(time.Now().Add(5 * time.Second)))
	if _, err := client.Write([]byte("{\"session\":\"lead\"}\n")); err != nil {
		t.Fatal(err)
	}
	obs.LogCleanup(client.Close())
	select {
	case <-hungUp:
	case <-time.After(5 * time.Second):
		t.Fatal("the inbound watcher never returned after the client hung up")
	}
}
