package transcripts

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestTallyStatusIsTheEndOfTheLastTurn(t *testing.T) {
	cases := map[string]struct {
		lines string
		want  state.AgentStatus
	}{
		"replied": {
			lines: `{"ts":"t1","role":"user","text":"q"}` + "\n" + `{"ts":"t2","role":"assistant","text":"a"}` + "\n",
			want:  state.AgentReplied,
		},
		"open": {
			lines: `{"ts":"t1","role":"user","text":"q"}` + "\n",
			want:  state.AgentOpen,
		},
		"interrupted": {
			lines: `{"ts":"t1","role":"user","text":"q"}` + "\n" + `{"ts":"t2","role":"notice","kind":"turn_interrupted"}` + "\n",
			want:  state.AgentInterrupted,
		},
		"open again after an interruption": {
			lines: `{"ts":"t1","role":"user","text":"q"}` + "\n" + `{"ts":"t2","role":"notice","kind":"turn_interrupted"}` + "\n" + `{"ts":"t3","role":"user","text":"encore"}` + "\n",
			want:  state.AgentOpen,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "s.jsonl")
			writeFile(t, path, tc.lines)
			if got := NewCache(quietLog()).Tally(path); got.Status != tc.want {
				t.Fatalf("status = %q, want %q", got.Status, tc.want)
			}
		})
	}
}

func TestTallyBusyMsSumsTheDurationOfEveryAssistantTurn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, path, `{"ts":"t1","role":"user","text":"q","dur_ms":900}`+"\n"+
		`{"ts":"t2","role":"assistant","text":"a","dur_ms":1000}`+"\n"+
		`{"ts":"t3","role":"assistant","text":"b","dur_ms":2500}`+"\n")
	if got := NewCache(quietLog()).Tally(path); got.BusyMs != 3500 {
		t.Fatalf("busy = %d, want 3500 (user entries excluded)", got.BusyMs)
	}
}
