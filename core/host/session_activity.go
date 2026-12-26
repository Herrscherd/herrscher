package host

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func messageCount(ctx context.Context, folds *transcripts.Cache, path string) *int {
	tally, complete := folds.TallyWithin(ctx, path)
	if !complete || tally.Entries == 0 {
		return nil
	}
	count := tally.Messages
	return &count
}
