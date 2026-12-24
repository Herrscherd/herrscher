package connectors

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/deadline"
)

type postedLinks struct {
	mu          sync.Mutex
	closed      bool
	withdrawals []Withdrawal
	wait        time.Duration
}

func (l *postedLinks) post(send func() (Withdrawal, error), refused func(error)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		slog.Warn("a sign in handed a link after it ended, which was not posted")
		return
	}
	withdraw, err := send()
	l.withdrawals = append(l.withdrawals, withdraw)
	if err != nil {
		refused(err)
	}
}

func (l *postedLinks) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closed = true
}

func (l *postedLinks) withdraw(ctx context.Context) bool {
	l.mu.Lock()
	withdrawals := l.withdrawals
	l.withdrawals = nil
	l.mu.Unlock()
	bounded, cancel := context.WithTimeout(context.WithoutCancel(ctx), l.wait)
	defer cancel()
	withdrawn := true
	for _, withdraw := range withdrawals {
		var done bool
		if !deadline.Within(bounded, func() { done = withdraw(bounded) }) {
			return false
		}
		withdrawn = done && withdrawn
	}
	return withdrawn
}
