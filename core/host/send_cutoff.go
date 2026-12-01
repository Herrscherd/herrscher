package host

import "sync/atomic"

type sendCutoff struct {
	cut atomic.Bool
}

func (c *sendCutoff) cutOff() {
	if c != nil {
		c.cut.Store(true)
	}
}

func (c *sendCutoff) isCut() bool {
	return c != nil && c.cut.Load()
}
