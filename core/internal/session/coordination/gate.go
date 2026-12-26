package coordination

import "context"

type gate chan struct{}

func newGate() gate {
	return make(gate, 1)
}

func (g gate) enter(ctx context.Context) (func(), error) {
	select {
	case g <- struct{}{}:
		return g.leave, nil
	default:
	}
	select {
	case g <- struct{}{}:
		return g.leave, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (g gate) leave() {
	<-g
}
