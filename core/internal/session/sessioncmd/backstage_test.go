package sessioncmd

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/backstage"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
)

type backstageStub struct {
	asked []int
	names []string
	view  backstage.View
	err   error
}

func (s *backstageStub) Read(_ context.Context, session string, limit int) (backstage.View, error) {
	s.names = append(s.names, session)
	s.asked = append(s.asked, limit)
	return s.view, s.err
}

func runBackstage(t *testing.T, stub *backstageStub, args ...string) (string, error) {
	t.Helper()
	declare := func(_ *clitext.Messages, name func(verb string) contracts.Name) contracts.LeafNode {
		return Backstage(name, stub)
	}
	return run(t, declare, i18n.English, append([]string{verbBackstage}, args...)...)
}

func TestBackstageRendersTheViewAsJSON(t *testing.T) {
	stub := &backstageStub{view: backstage.View{
		Session: "lead", Limit: 2, Truncated: true, Hidden: true, Unreadable: 1,
		Lines: []backstage.Line{{Date: "2026-01-01T10:00:00Z", From: "lead", To: "w1", Kind: exchange.Brief, Text: "cherche"}},
	}}

	out, err := runBackstage(t, stub, "--name", "Lead", "--limit", "2")
	if err != nil {
		t.Fatal(err)
	}
	want := `{"session":"lead","limit":2,"truncated":true,"hidden":true,"unreadable":1,"entries":[{"date":"2026-01-01T10:00:00Z","from":"lead","to":"w1","kind":"` +
		string(exchange.Brief) + `","text":"cherche"}]}`
	if out != want {
		t.Fatalf("backstage = %s, want %s", out, want)
	}
	if stub.names[0] != "lead" {
		t.Fatalf("read the backstage of %q, want the session name lead", stub.names[0])
	}
}

func TestBackstageReadsTheLimit(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want int
	}{
		{name: "none given", want: backstageDefaultLimit},
		{name: "no ceiling", args: []string{"--limit", "5000"}, want: 5000},
		{name: "every entry", args: []string{"--limit", "0"}, want: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &backstageStub{}
			if _, err := runBackstage(t, stub, append([]string{"--name", "lead"}, tc.args...)...); err != nil {
				t.Fatal(err)
			}
			if stub.asked[0] != tc.want {
				t.Fatalf("limit = %d, want %d", stub.asked[0], tc.want)
			}
		})
	}
}

func TestBackstageRefusesALimitThatIsNotANonNegativeInteger(t *testing.T) {
	for _, raw := range []string{"abc", "-1", "1.5"} {
		stub := &backstageStub{}
		if _, err := runBackstage(t, stub, "--name", "lead", "--limit="+raw); !errors.Is(err, errBackstageLimit) {
			t.Fatalf("--limit=%s gives %v, want errBackstageLimit", raw, err)
		}
		if len(stub.asked) != 0 {
			t.Fatalf("--limit=%s read the backstage", raw)
		}
	}
}

func TestBackstageReturnsTheErrorOfTheReading(t *testing.T) {
	boom := errors.New("autorisation indisponible")
	if _, err := runBackstage(t, &backstageStub{err: boom}, "--name", "lead"); !errors.Is(err, boom) {
		t.Fatalf("error = %v, want the reading's", err)
	}
}
