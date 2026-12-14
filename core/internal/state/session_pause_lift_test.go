package state

import (
	"path/filepath"
	"testing"
)

func TestLiftPausedReasonOnlyClearsTheReasonItIsGiven(t *testing.T) {
	cases := []struct {
		name   string
		paused string
		want   string
	}{
		{name: "a budget pause set meanwhile survives", paused: "cost", want: "cost"},
		{name: "the folder pause is lifted", paused: PausedWorkdirGone, want: ""},
		{name: "no pause stays none", paused: "", want: ""},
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

			if err := st.LiftPausedReason("s", PausedWorkdirGone); err != nil {
				t.Fatal(err)
			}

			sess, _ := st.FindSession("s")
			if sess.PausedReason != tc.want {
				t.Fatalf("PausedReason = %q, want %q", sess.PausedReason, tc.want)
			}
		})
	}
}
