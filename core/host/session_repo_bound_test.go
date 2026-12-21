package host

import (
	"strings"
	"testing"
	"time"
)

func TestSessionGitAndRemoteBoundsAreOneMinute(t *testing.T) {
	reg := productionRegistry(t)
	for _, words := range [][]string{
		{"session", "commit"},
		{"session", "rewind"},
		{"session", "push"},
	} {
		t.Run(strings.Join(words, " "), func(t *testing.T) {
			facts, ok := reg.Index().Mounted(words)
			if !ok {
				t.Fatalf("%v is not mounted", words)
			}
			if facts.Bound != time.Minute {
				t.Fatalf("bound = %v, want 1m0s", facts.Bound)
			}
		})
	}
}
