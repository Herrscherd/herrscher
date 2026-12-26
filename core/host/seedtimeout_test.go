package host

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
)

func noEnv(string) string { return "" }

func TestResolveSeedTimeoutUnsetMeansZero(t *testing.T) {
	got, err := resolveSeedTimeout("", noEnv, clitext.NewMessages())
	if err != nil {
		t.Fatalf("resolveSeedTimeout: %v", err)
	}
	if got != 0 {
		t.Fatalf("got %v, want 0; an unset timeout must leave the historical cap alone", got)
	}
}

func TestResolveSeedTimeoutParamWins(t *testing.T) {
	env := func(k string) string {
		if k == EnvSeedTimeout {
			return "5s"
		}
		return ""
	}
	got, err := resolveSeedTimeout("5m", env, clitext.NewMessages())
	if err != nil {
		t.Fatalf("resolveSeedTimeout: %v", err)
	}
	if got != 5*time.Minute {
		t.Fatalf("got %v, want 5m", got)
	}
}

func TestResolveSeedTimeoutFallsBackToEnv(t *testing.T) {
	env := func(k string) string {
		if k == EnvSeedTimeout {
			return "45s"
		}
		return ""
	}
	got, err := resolveSeedTimeout("", env, clitext.NewMessages())
	if err != nil {
		t.Fatalf("resolveSeedTimeout: %v", err)
	}
	if got != 45*time.Second {
		t.Fatalf("got %v, want 45s", got)
	}
}

func TestResolveSeedTimeoutRefusesBadValues(t *testing.T) {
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
				if k == EnvSeedTimeout {
					return tc.env
				}
				return ""
			}
			if _, err := resolveSeedTimeout(tc.raw, env, clitext.NewMessages()); err == nil {
				t.Fatalf("resolveSeedTimeout(%q, env=%q) accepted a value it must refuse", tc.raw, tc.env)
			}
		})
	}
}

func TestResolveSeedTimeoutAcceptsTheCap(t *testing.T) {
	got, err := resolveSeedTimeout(seedMaxTurnTimeout.String(), noEnv, clitext.NewMessages())
	if err != nil {
		t.Fatalf("resolveSeedTimeout at the cap: %v", err)
	}
	if got != seedMaxTurnTimeout {
		t.Fatalf("got %v, want %v", got, seedMaxTurnTimeout)
	}
}

func TestResolveSeedTimeoutAboveCapNamesTheCap(t *testing.T) {
	_, err := resolveSeedTimeout("31m", noEnv, clitext.NewMessages())
	if !errors.Is(err, backlog.ErrTimeout) {
		t.Fatalf("err = %v, want backlog.ErrTimeout", err)
	}
	if !strings.Contains(err.Error(), seedMaxTurnTimeout.String()) {
		t.Fatalf("err = %q, want it to name the cap %s", err, seedMaxTurnTimeout)
	}
}
