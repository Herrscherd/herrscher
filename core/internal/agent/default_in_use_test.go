package agent

import (
	"errors"
	"log/slog"
	"strings"
	"testing"
)

type defaultFile struct {
	name string
	err  error
}

func (f defaultFile) Default() (string, error) { return f.name, f.err }

func (defaultFile) Get(name string) (Agent, bool) { return Agent{Name: name}, name == "rin" }

func TestDefaultInUseIgnoresADefaultItCannotUseAndLogsIt(t *testing.T) {
	cases := []struct {
		name   string
		source defaultFile
		want   string
		logged string
	}{
		{name: "an existing agent", source: defaultFile{name: "rin"}, want: "rin"},
		{name: "no default", source: defaultFile{}},
		{name: "an agent that is gone", source: defaultFile{name: "ghost"}, logged: "agent=ghost"},
		{name: "an unreadable file", source: defaultFile{err: errors.New("disk gone")}, logged: "disk gone"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var logged strings.Builder
			got := DefaultInUse(tc.source, slog.New(slog.NewTextHandler(&logged, nil)))
			if got != tc.want {
				t.Fatalf("DefaultInUse = %q, want %q", got, tc.want)
			}
			if (tc.logged == "") != (logged.Len() == 0) || !strings.Contains(logged.String(), tc.logged) {
				t.Fatalf("log = %q, want it to hold %q", logged.String(), tc.logged)
			}
		})
	}
}
