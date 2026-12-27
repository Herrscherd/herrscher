package oneshot

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
)

func noEnv(string) string { return "" }

func TestTheTimeoutOfATurnIsZeroWhenUnset(t *testing.T) {
	got, err := ParseTimeout("", noEnv, clitext.NewMessages())
	if err != nil {
		t.Fatalf("ParseTimeout: %v", err)
	}
	if got != 0 {
		t.Fatalf("got %v, want 0; an unset timeout must leave the historical cap alone", got)
	}
}

func TestTheTimeoutOfATurnIsTheOneOfTheFlagFirst(t *testing.T) {
	env := func(k string) string {
		if k == EnvTimeout {
			return "5s"
		}
		return ""
	}
	got, err := ParseTimeout("5m", env, clitext.NewMessages())
	if err != nil {
		t.Fatalf("ParseTimeout: %v", err)
	}
	if got != 5*time.Minute {
		t.Fatalf("got %v, want 5m", got)
	}
}

func TestTheTimeoutOfATurnFallsBackToTheEnvironment(t *testing.T) {
	env := func(k string) string {
		if k == EnvTimeout {
			return "45s"
		}
		return ""
	}
	got, err := ParseTimeout("", env, clitext.NewMessages())
	if err != nil {
		t.Fatalf("ParseTimeout: %v", err)
	}
	if got != 45*time.Second {
		t.Fatalf("got %v, want 45s", got)
	}
}

func TestTheTimeoutOfATurnRefusesBadValues(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		env  string
	}{
		{"param illisible", "bientôt", ""},
		{"param nul", "0s", ""},
		{"param négatif", "-1m", ""},
		{"env illisible", "", "bientôt"},
		{"env nul", "", "0"},
		{"param au-dessus du plafond", "31m", ""},
		{"env au-dessus du plafond", "", "1h"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := func(k string) string {
				if k == EnvTimeout {
					return tc.env
				}
				return ""
			}
			if _, err := ParseTimeout(tc.raw, env, clitext.NewMessages()); err == nil {
				t.Fatalf("ParseTimeout(%q, env=%q) accepted a value it must refuse", tc.raw, tc.env)
			}
		})
	}
}

func TestTheTimeoutOfATurnReachesTheCap(t *testing.T) {
	got, err := ParseTimeout(MaxTimeout.String(), noEnv, clitext.NewMessages())
	if err != nil {
		t.Fatalf("ParseTimeout at the cap: %v", err)
	}
	if got != MaxTimeout {
		t.Fatalf("got %v, want %v", got, MaxTimeout)
	}
}

func TestTheTimeoutOfATurnNamesTheCapItExceeds(t *testing.T) {
	_, err := ParseTimeout("31m", noEnv, clitext.NewMessages())
	if !errors.Is(err, backlog.ErrTimeout) {
		t.Fatalf("err = %v, want backlog.ErrTimeout", err)
	}
	if !strings.Contains(err.Error(), MaxTimeout.String()) {
		t.Fatalf("err = %q, want it to name the cap %s", err, MaxTimeout)
	}
}
