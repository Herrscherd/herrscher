package checkpointcmd

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint/rewind"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
)

func TestMain(m *testing.M) {
	os.Exit(gitenvtest.RunMain(m))
}

type nobody struct{}

func (nobody) Fork(context.Context, string, string, string) error { return errors.ErrUnsupported }

func (nobody) Discard(context.Context, string) error { return nil }

func (nobody) Resume(string, string) error { return nil }

func mounted(t *testing.T, worktree string) *cli.Registry {
	t.Helper()
	messages := clitext.NewMessages()
	desk := rewind.NewDesk(rewind.Needs{
		Messages: messages,
		Store:    &checkpoint.Store{},
		Find: func(name string) (rewind.Session, error) {
			return rewind.Session{Name: name, Key: "inc", Worktree: worktree}, nil
		},
		ClaimIdle:     func(string) (func(), bool) { return func() {}, true },
		Conversations: func(rewind.Session) (conversation.Store, error) { return conversation.Store{}, nil },
		Daemon:        func(context.Context) (rewind.Daemon, bool) { return nobody{}, true },
	})
	leaves, err := SessionCommands(Needs{
		Messages:    messages,
		Desk:        desk,
		Language:    func(string) i18n.Language { return i18n.French },
		RewindLimit: time.Minute,
		ForkLimit:   time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	var failures []error
	family := command.Family(cli.TreeName("session", &failures), contracts.RoleOperator, leaves...)
	reg := cli.NewRegistry(messages)
	if err := errors.Join(append(failures, reg.MountNative(family))...); err != nil {
		t.Fatal(err)
	}
	return reg
}

func dispatch(t *testing.T, reg *cli.Registry, args ...string) (contracts.Result, error) {
	t.Helper()
	ctx := authz.WithPrincipal(t.Context(), authz.Principal{ID: authz.LocalPrincipal})
	return reg.Dispatch(ctx, append([]string{"session"}, args...))
}

func rendered(t *testing.T, points []rewind.Point) string {
	t.Helper()
	text, err := listing{views: viewsOf(points), language: i18n.French}.RenderText(clitext.NewMessages(), i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestTheListingFollowsTheLanguageOfItsSession(t *testing.T) {
	if got := rendered(t, nil); got != "aucun point de contrôle" {
		t.Fatalf("an empty listing reads %q", got)
	}
}

func TestTheListingTellsTheFilesUnderTheirCheckpoint(t *testing.T) {
	at := time.Date(2026, 3, 4, 15, 7, 0, 0, time.Local)
	points := []rewind.Point{
		{Index: 1, At: at, Text: "ajoute une file", Changes: []checkpoint.Change{{Path: "queue.go", Added: 12, Removed: 3}}},
		{Index: 2, At: at.Add(time.Minute), Text: "teste"},
	}
	want := "1  15:07  ajoute une file\n      queue.go  +12 -3\n2  15:08  teste"
	if got := rendered(t, points); got != want {
		t.Fatalf("the listing reads\n%s\nwant\n%s", got, want)
	}
}

func TestTheListingIsAnArrayInJSON(t *testing.T) {
	at := time.Date(2026, 3, 4, 15, 7, 0, 0, time.Local)
	cases := map[string]struct {
		points []rewind.Point
		want   string
	}{
		"none": {want: `[]`},
		"one without a change": {
			points: []rewind.Point{{Index: 1, At: at, Turn: "t1", Text: "avant", Conversation: "u1"}},
			want:   `[{"index":1,"at":"15:07","turn":"t1","text":"avant","conversation":"u1","files":[]}]`,
		},
	}
	for name, tc := range cases {
		raw, err := json.Marshal(listing{views: viewsOf(tc.points), language: i18n.French})
		if err != nil {
			t.Fatal(err)
		}
		if string(raw) != tc.want {
			t.Errorf("%s = %s, want %s", name, raw, tc.want)
		}
	}
}

func TestACheckpointNumberIsAPositiveInteger(t *testing.T) {
	reg := mounted(t, t.TempDir())
	for _, position := range []string{"0", "-1", "deux"} {
		if _, err := dispatch(t, reg, "rewind", "--name", "alpha", "--to", position, "--what", "code"); !errors.Is(err, errPosition) {
			t.Errorf("rewind to %q = %v, want %v", position, err, errPosition)
		}
		if _, err := dispatch(t, reg, "fork", "--name", "alpha", "--to", position); !errors.Is(err, errPosition) {
			t.Errorf("fork to %q = %v, want %v", position, err, errPosition)
		}
	}
}

func TestAnUnknownScopeIsAnsweredWithEveryScope(t *testing.T) {
	_, err := dispatch(t, mounted(t, t.TempDir()), "rewind", "--name", "alpha", "--to", "1", "--what", "everything")
	if !errors.Is(err, rewind.ErrScopeUnknown) {
		t.Fatalf("err = %v, want %v", err, rewind.ErrScopeUnknown)
	}
	for _, scope := range rewind.Scopes() {
		if !strings.Contains(err.Error(), string(scope)) {
			t.Errorf("%q misses the scope %q", err, scope)
		}
	}
}

func TestASessionWithoutCheckpointsIsRefusedWithItsNotice(t *testing.T) {
	_, err := dispatch(t, mounted(t, ""), "checkpoints", "--name", "alpha")
	noticed, ok := errors.AsType[contracts.NoticeError](err)
	if !ok {
		t.Fatalf("err = %v carries no notice", err)
	}
	notice := noticed.Notice()
	if notice.Code != contracts.CodeSessionNotCheckpointable || len(notice.Args) != 1 || notice.Args[0].Value() != "alpha" {
		t.Fatalf("notice = %+v, want the one that names alpha", notice)
	}
	refusal, _ := errors.AsType[*rewind.NotCheckpointableError](err)
	if got, want := refusal.Phrase(clitext.NewMessages(), i18n.French), "la session « alpha » n'a pas de points de contrôle : elle ne tourne dans aucun worktree propre, est un scratch ou tourne sur un autre hôte"; got != want {
		t.Errorf("french = %q, want %q", got, want)
	}
	if got, want := refusal.Error(), refusal.Phrase(clitext.NewMessages(), i18n.English); got != want {
		t.Errorf("the refusal reads %q and its english catalog text %q", got, want)
	}
}
