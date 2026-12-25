package state

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

func TestLiftPausedReasonOnlyClearsTheReasonItIsGiven(t *testing.T) {
	cases := []struct {
		name   string
		paused pause.Reason
		want   pause.Reason
	}{
		{name: "a budget pause set meanwhile survives", paused: pause.Cost, want: pause.Cost},
		{name: "the folder pause is lifted", paused: pause.WorkdirGone, want: 0},
		{name: "no pause stays none", paused: 0, want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := NewState(filepath.Join(t.TempDir(), "state.json"))
			if err := st.AddSessionInSlot(Session{Name: "s", ChannelID: "c1", Incarnation: "i1"}, nil); err != nil {
				t.Fatal(err)
			}
			if err := st.SetPausedReason("s", tc.paused); err != nil {
				t.Fatal(err)
			}

			if err := st.LiftPausedReason("s", pause.WorkdirGone); err != nil {
				t.Fatal(err)
			}

			sess, _ := st.FindSession("s")
			if sess.PausedReason != tc.want {
				t.Fatalf("PausedReason = %v, want %v", sess.PausedReason, tc.want)
			}
		})
	}
}
