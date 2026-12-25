package usage

import (
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestCompactionOfBoundsWhatTheBackendSends(t *testing.T) {
	tests := []struct {
		name  string
		stats contracts.CompactStats
		want  Compaction
	}{
		{
			name: "a plausible stage is copied as it is",
			stats: contracts.CompactStats{
				Stage: "oak", Outcome: contracts.CompactDone, Calls: 3, Kept: 1, Truncated: 2, Pruned: 4, CharsBefore: 1000,
				CharsAfter: 200, TokensRemoved: 300, Requests: 5, RequestTokens: 900, Duration: time.Second,
			},
			want: Compaction{
				Stage: "oak", Outcome: contracts.CompactDone, Calls: 3, Kept: 1, Truncated: 2, Pruned: 4, CharsBefore: 1000,
				CharsAfter: 200, TokensRemoved: 300, Requests: 5, RequestTokens: 900, Duration: time.Second,
			},
		},
		{
			name:  "negative lengths and duration read as zero",
			stats: contracts.CompactStats{Stage: "oak", Outcome: contracts.CompactDone, CharsBefore: -5, CharsAfter: -3, Duration: -time.Second},
			want:  Compaction{Stage: "oak", Outcome: contracts.CompactDone},
		},
		{
			name:  "characters after are capped at the characters before",
			stats: contracts.CompactStats{Stage: "oak", Outcome: contracts.CompactDone, CharsBefore: 100, CharsAfter: 250},
			want:  Compaction{Stage: "oak", Outcome: contracts.CompactDone, CharsBefore: 100, CharsAfter: 100},
		},
		{
			name:  "negative characters before leave no characters after",
			stats: contracts.CompactStats{Stage: "oak", Outcome: contracts.CompactDone, CharsBefore: -10, CharsAfter: 40},
			want:  Compaction{Stage: "oak", Outcome: contracts.CompactDone},
		},
		{
			name:  "a negative call count reads as zero",
			stats: contracts.CompactStats{Stage: "oak", Outcome: contracts.CompactDone, Calls: -3},
			want:  Compaction{Stage: "oak", Outcome: contracts.CompactDone},
		},
		{
			name:  "a negative kept count reads as zero",
			stats: contracts.CompactStats{Stage: "oak", Outcome: contracts.CompactDone, Kept: -3},
			want:  Compaction{Stage: "oak", Outcome: contracts.CompactDone},
		},
		{
			name:  "a negative truncated count reads as zero",
			stats: contracts.CompactStats{Stage: "oak", Outcome: contracts.CompactDone, Truncated: -3},
			want:  Compaction{Stage: "oak", Outcome: contracts.CompactDone},
		},
		{
			name:  "a negative pruned count reads as zero",
			stats: contracts.CompactStats{Stage: "oak", Outcome: contracts.CompactDone, Pruned: -3},
			want:  Compaction{Stage: "oak", Outcome: contracts.CompactDone},
		},
		{
			name:  "a negative token count reads as zero",
			stats: contracts.CompactStats{Stage: "oak", Outcome: contracts.CompactDone, TokensRemoved: -300},
			want:  Compaction{Stage: "oak", Outcome: contracts.CompactDone},
		},
		{
			name:  "a negative request count reads as zero",
			stats: contracts.CompactStats{Stage: "oak", Outcome: contracts.CompactDone, Requests: -1},
			want:  Compaction{Stage: "oak", Outcome: contracts.CompactDone},
		},
		{
			name:  "a negative request token count reads as zero",
			stats: contracts.CompactStats{Stage: "oak", Outcome: contracts.CompactDone, RequestTokens: -900},
			want:  Compaction{Stage: "oak", Outcome: contracts.CompactDone},
		},
		{
			name:  "a duration beyond a day is capped at a day",
			stats: contracts.CompactStats{Stage: "oak", Outcome: contracts.CompactDone, Duration: 1000 * time.Hour},
			want:  Compaction{Stage: "oak", Outcome: contracts.CompactDone, Duration: maxCompactionDuration},
		},
		{
			name:  "a stage name beyond the cap is cut to its first runes",
			stats: contracts.CompactStats{Stage: strings.Repeat("é", 100), Outcome: contracts.CompactDone},
			want:  Compaction{Stage: strings.Repeat("é", maxStageRunes), Outcome: contracts.CompactDone},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CompactionOf(tc.stats); *got != tc.want {
				t.Fatalf("CompactionOf = %+v, want %+v", *got, tc.want)
			}
		})
	}
}
