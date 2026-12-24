// Package deadline bounds work that cannot be cancelled by the context of whoever waits for it.
package deadline

import "context"

// Within starts run and reports whether it returned before ctx ended. A run that outlives ctx goes on in the background.
func Within(ctx context.Context, run func()) bool {
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		run()
	}()
	select {
	case <-finished:
		return true
	case <-ctx.Done():
		return false
	}
}
