package eventsocket

import (
	"net"
	"sync"
	"sync/atomic"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const subscriberBuffer = 256

const publishWriteTimeout = 2 * time.Second

type subscriber struct {
	conn       net.Conn
	ch         chan []byte
	priorityMu sync.Mutex
	priority   [][]byte
	dropped    atomic.Bool
}

func (sub *subscriber) write(event contracts.EventFrame) bool {
	line, err := frameLine(event)
	return err == nil && sub.send(line)
}

func (sub *subscriber) send(line []byte) bool {
	obs.LogCleanup(sub.conn.SetWriteDeadline(time.Now().Add(publishWriteTimeout)))
	_, err := sub.conn.Write(line)
	return err == nil
}

func (sub *subscriber) enqueuePriority(line []byte) {
	sub.priorityMu.Lock()
	sub.priority = append(sub.priority, line)
	sub.priorityMu.Unlock()

	select {
	case sub.ch <- nil:
	default:
	}
}

func (sub *subscriber) next() ([]byte, bool) {
	for {
		sub.priorityMu.Lock()
		if len(sub.priority) > 0 {
			line := sub.priority[0]
			sub.priority[0] = nil
			sub.priority = sub.priority[1:]
			sub.priorityMu.Unlock()
			return line, true
		}
		sub.priorityMu.Unlock()

		line, ok := <-sub.ch
		if !ok {
			return nil, false
		}
		if line != nil || sub.dropped.Load() {
			return line, true
		}
	}
}
