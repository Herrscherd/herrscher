package host

import (
	"testing"
	"time"
)

func TestAWaitIsWrittenForAHuman(t *testing.T) {
	cases := []struct {
		wait time.Duration
		want string
	}{
		{0, "0ms"},
		{50 * time.Millisecond, "50ms"},
		{999 * time.Millisecond, "999ms"},
		{time.Second, "1s"},
		{1100 * time.Millisecond, "1s"},
		{1500 * time.Millisecond, "2s"},
		{59 * time.Second, "59s"},
		{59*time.Second + 600*time.Millisecond, "1m"},
		{90 * time.Second, "1m30s"},
		{810 * time.Second, "13m30s"},
		{59*time.Minute + 59*time.Second, "59m59s"},
		{59*time.Minute + 59*time.Second + 600*time.Millisecond, "1h"},
		{time.Hour, "1h"},
		{90 * time.Minute, "1h30m"},
		{2*time.Hour + 5*time.Second, "2h5s"},
		{3*time.Hour + 2*time.Minute + time.Second, "3h2m1s"},
	}
	for _, c := range cases {
		if got := humanWait(c.wait); got != c.want {
			t.Errorf("humanWait(%v) = %q, want %q", c.wait, got, c.want)
		}
	}
}
