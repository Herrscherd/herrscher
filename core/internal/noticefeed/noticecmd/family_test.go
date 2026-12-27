package noticecmd_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/noticefeed"
	"github.com/Herrscherd/herrscher/core/internal/noticefeed/noticecmd"
)

type nobody struct{}

func (nobody) Publish(string, contracts.Event) {}

func (nobody) Listening() bool { return false }

type subtrees map[string]string

func (subtrees) Acting(principal authz.Principal) string {
	if principal.Session != "" {
		return owners(principal.Session)
	}
	return principal.ID
}

func (s subtrees) InSubtree(caller, target string) bool {
	return caller == target || s[target] == caller
}

func owners(session string) string {
	return map[string]string{"alpha": "ana", "child": "ana", "beta": "bob"}[session]
}

type bench struct {
	feed *noticefeed.Feed
	reg  *cli.Registry
}

func newBench(t *testing.T, ownerOf func(session string) string) bench {
	t.Helper()
	feed := noticefeed.New(nobody{}, ownerOf)
	family, err := noticecmd.Family(noticecmd.Needs{Feed: feed, People: subtrees{"child": "alpha"}})
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if mountErr := reg.MountNative(family); mountErr != nil {
		t.Fatal(mountErr)
	}
	return bench{feed: feed, reg: reg}
}

func (b bench) shown(ctx context.Context, t *testing.T, lang i18n.Language, args ...string) string {
	t.Helper()
	result, err := b.reg.Dispatch(ctx, append([]string{"notice", "list"}, args...))
	if err != nil {
		t.Fatal(err)
	}
	text, err := cli.Render(clitext.NewMessages(), result, nil, len(args) > 0, lang)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

type listed struct {
	Session string                 `json:"session"`
	At      string                 `json:"at"`
	Notice  *contracts.Notice      `json:"notice"`
	Summary *contracts.TurnSummary `json:"summary"`
}

func (b bench) listed(ctx context.Context, t *testing.T) []listed {
	t.Helper()
	var entries []listed
	if err := json.Unmarshal([]byte(b.shown(ctx, t, i18n.English, "--json")), &entries); err != nil {
		t.Fatal(err)
	}
	return entries
}

func theOwner(t *testing.T) context.Context {
	t.Helper()
	return authz.WithPrincipal(authz.WithHolder(t.Context(), authz.Human(authz.RoleOwner)), authz.Principal{ID: authz.LocalPrincipal})
}

func person(t *testing.T, id string) context.Context {
	t.Helper()
	return authz.WithPrincipal(t.Context(), authz.Principal{ID: id})
}

func session(t *testing.T, name string) context.Context {
	t.Helper()
	return authz.WithPrincipal(t.Context(), authz.SessionPrincipal(name))
}

func merged() contracts.Notice { return contracts.Notice{Code: contracts.CodeSessionPRMerged} }

func TestAnAnnouncementIsListedForTheOwnerOfItsSessionOnly(t *testing.T) {
	b := newBench(t, owners)
	b.feed.FleetAbout("alpha", merged())
	for name, reader := range map[string]struct {
		sees func() []listed
		want int
	}{
		"its owner":      {func() []listed { return b.listed(person(t, "ana"), t) }, 1},
		"another person": {func() []listed { return b.listed(person(t, "bob"), t) }, 0},
		"the owner role": {func() []listed { return b.listed(theOwner(t), t) }, 1},
	} {
		if got := len(reader.sees()); got != reader.want {
			t.Errorf("%s sees %d entries, want %d", name, got, reader.want)
		}
	}
}

func TestADeletedSessionsAnnouncementStaysWithItsOwner(t *testing.T) {
	deleted := false
	b := newBench(t, func(session string) string {
		if deleted {
			return ""
		}
		return owners(session)
	})
	b.feed.Announce("beta", merged())
	deleted = true
	if got := len(b.listed(person(t, "ana"), t)); got != 0 {
		t.Fatalf("another person sees %d entries of a deleted session, want none", got)
	}
	if got := len(b.listed(person(t, "bob"), t)); got != 1 {
		t.Fatalf("the owner of the deleted session sees %d entries, want 1", got)
	}
}

func TestAnEntryWithoutAnOwnerIsSeenOnlyByTheOwnerRole(t *testing.T) {
	b := newBench(t, func(string) string { return "" })
	b.feed.Announce("alpha", merged())
	if got := len(b.listed(person(t, "ana"), t)); got != 0 {
		t.Fatalf("a person sees %d entries without an owner, want none", got)
	}
	if got := len(b.listed(theOwner(t), t)); got != 1 {
		t.Fatalf("the owner role sees %d entries without an owner, want 1", got)
	}
}

func TestASessionCallerSeesOnlyItsOwnSubtree(t *testing.T) {
	b := newBench(t, func(string) string { return "ana" })
	b.feed.Announce("alpha", merged())
	b.feed.Announce("other", merged())
	b.feed.Announce("child", merged())
	entries := b.listed(session(t, "alpha"), t)
	if len(entries) != 2 || entries[0].Session != "alpha" || entries[1].Session != "child" {
		t.Fatalf("session alpha sees %v, want its own entry and the one of its child", entries)
	}
}

func TestAFleetNoticeIsNotListedForASessionCaller(t *testing.T) {
	b := newBench(t, owners)
	b.feed.Fleet(contracts.Notice{Code: contracts.CodeHostOffline})
	if got := len(b.listed(session(t, "alpha"), t)); got != 0 {
		t.Fatalf("a session caller sees %d fleet notices, want none", got)
	}
	if got := len(b.listed(person(t, "ana"), t)); got != 1 {
		t.Fatalf("a person sees %d fleet notices, want 1", got)
	}
}

func TestTheJSONOfAnEmptyListIsAnEmptyArray(t *testing.T) {
	if got := strings.TrimSpace(newBench(t, owners).shown(person(t, "ana"), t, i18n.English, "--json")); got != "[]" {
		t.Fatalf("empty list is %q, want []", got)
	}
}

func TestTheListIsToldInTheLanguageOfTheCaller(t *testing.T) {
	caller := person(t, "ana")
	empty := newBench(t, owners)
	full := newBench(t, owners)
	files, millis := 2, int64(1500)
	for _, summary := range []*contracts.TurnSummary{{}, {Files: &files, DurationMs: &millis, ReadyToPush: true}} {
		full.feed.Announce("alpha", contracts.Notice{Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text("Detail", "boom")}})
		full.feed.Publish("alpha", contracts.Event{T: eventwire.EventReply, Done: true, Summary: summary})
		text := messagesOf(i18n.French)
		want := text.Text(clitext.NoticeTurnNotReady, nil)
		if summary.ReadyToPush {
			want = text.Text(clitext.NoticeTurnReady, nil)
		}
		shown := full.shown(caller, t, i18n.French)
		if !strings.Contains(shown, want) || !strings.Contains(shown, "boom") || strings.Contains(shown, "<no value>") {
			t.Errorf("listed %q, want the notice and %q", shown, want)
		}
	}
	if got, want := strings.TrimSpace(empty.shown(caller, t, i18n.French)), messagesOf(i18n.French).Text(clitext.NoticeListEmpty, nil); got != want {
		t.Errorf("empty list told %q, want %q", got, want)
	}
}

func messagesOf(lang i18n.Language) *clitext.Translator { return clitext.NewMessages().For(lang) }
