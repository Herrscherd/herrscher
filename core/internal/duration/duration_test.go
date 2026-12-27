package duration_test

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/duration"
)

func TestADurationIsReadOrItsRefusalSaysWhy(t *testing.T) {
	cases := map[string]struct {
		value string
		want  time.Duration
		err   string
	}{
		"a duration is read":             {value: "45s", want: 45 * time.Second},
		"the shortest is accepted":       {value: "1s", want: time.Second},
		"the longest is accepted":        {value: "5m", want: 5 * time.Minute},
		"words are refused":              {value: "soon", err: `--wait "soon" is not a duration (try 90s or 30m)`},
		"zero is refused":                {value: "0", err: "--wait must be positive, got 0s"},
		"a negative one is refused":      {value: "-1m", err: "--wait must be positive, got -1m0s"},
		"one below the range is refused": {value: "999ms", err: "--wait must be between 1s and 5m0s, got 999ms"},
		"one above the range is refused": {value: "6m", err: "--wait must be between 1s and 5m0s, got 6m0s"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := duration.Within("--wait", tc.value, time.Second, 5*time.Minute)
			if got != tc.want {
				t.Fatalf("duration = %s, want %s", got, tc.want)
			}
			if said := textOf(err); said != tc.err {
				t.Fatalf("error = %q, want %q", said, tc.err)
			}
		})
	}
}

func textOf(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
