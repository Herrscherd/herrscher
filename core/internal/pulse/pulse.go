// Package pulse repeats a step at a steady pace.
package pulse

import (
	"context"
	"time"
)

// Every runs step once per period until ctx ends. The first run comes after one period.
func Every(ctx context.Context, period time.Duration, step func(context.Context)) {
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			step(ctx)
		}
	}
}
