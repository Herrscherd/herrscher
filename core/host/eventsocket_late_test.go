package host

import (
	"net"
	"testing"
	"time"
)

func TestALateCursorForARemovedSubscriberIsIgnored(t *testing.T) {
	server, client := net.Pipe()
	t.Cleanup(func() {
		logCleanup(server.Close())
		logCleanup(client.Close())
	})
	sub := &subscriber{conn: server, ch: make(chan []byte, subscriberBuffer)}
	es := newEventSocket()
	es.subs[sub] = struct{}{}
	es.remove(sub)
	es.flagDropped(sub)
	if sub.dropped.Load() {
		t.Fatal("a removed subscriber was flagged as dropped")
	}
}

func TestALateCursorReadAfterRemovalDoesNotPanic(t *testing.T) {
	server, client := net.Pipe()
	t.Cleanup(func() { logCleanup(server.Close()) })
	sub := &subscriber{conn: server, ch: make(chan []byte, subscriberBuffer)}
	es := newEventSocket()
	es.subs[sub] = struct{}{}
	hungUp := make(chan struct{})
	go es.watchInbound(sub, es.journal.current(), true, func() { close(hungUp) })
	es.remove(sub)
	logCleanup(client.SetWriteDeadline(time.Now().Add(5 * time.Second)))
	if _, err := client.Write([]byte("{\"session\":\"lead\"}\n")); err != nil {
		t.Fatal(err)
	}
	logCleanup(client.Close())
	select {
	case <-hungUp:
	case <-time.After(5 * time.Second):
		t.Fatal("the inbound watcher never returned after the client hung up")
	}
}
