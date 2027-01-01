package devicelink

import (
	"context"
	"net"
	"sync"
	"time"
)

type commandGate struct {
	mu      sync.Mutex
	shut    bool
	running sync.WaitGroup
}

func newCommandGate() *commandGate {
	return &commandGate{}
}

func (g *commandGate) enter() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.shut {
		return false
	}
	g.running.Add(1)
	return true
}

func (g *commandGate) leave() {
	g.running.Done()
}

func (g *commandGate) close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.shut = true
}

func (g *commandGate) drain(wait time.Duration) {
	idle := make(chan struct{})
	go func() {
		g.running.Wait()
		close(idle)
	}()
	select {
	case <-idle:
	case <-time.After(wait):
	}
}

type gatedChannels struct {
	Channels

	gate *commandGate
}

func (c gatedChannels) ServeCommands(ctx context.Context, conn net.Conn, device Identity) {
	if !c.gate.enter() {
		return
	}
	defer c.gate.leave()
	c.Channels.ServeCommands(ctx, conn, device)
}
