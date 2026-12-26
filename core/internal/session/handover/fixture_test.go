package handover

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

var (
	errAccount = errors.New("no such account")
	errDisk    = errors.New("the disk is full")
	errHost    = errors.New("no such host")
)

func TestMain(m *testing.M) {
	os.Exit(gitenvtest.RunMain(m))
}

type sentMessage struct {
	target     string
	from       string
	text       string
	connection string
}

type world struct {
	sessions map[string]Session
	roots    map[string]string
	hosts    map[string]bool
	now      time.Time

	brief      func(session string) (string, error)
	accountErr error
	openErr    error
	sendErr    error
	forgets    bool

	checked []Opening
	asked   []string
	opened  []Opening
	sent    []sentMessage
}

func newWorld(sessions ...Session) *world {
	w := &world{
		sessions: make(map[string]Session),
		roots:    make(map[string]string),
		hosts:    map[string]bool{"": true, "spare": true},
		now:      time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC),
		brief:    func(session string) (string, error) { return "BRIEF of " + session, nil },
	}
	for _, session := range sessions {
		w.sessions[session.Name] = session
	}
	return w
}

func (w *world) desk() *Desk {
	return New(Needs{
		Sessions: w,
		Openings: w,
		Ask: func(_ context.Context, session, _ string) (string, error) {
			w.asked = append(w.asked, session)
			return w.brief(session)
		},
		Send: func(_ context.Context, target, from, text string) error {
			w.sent = append(w.sent, sentMessage{target: target, from: from, text: text, connection: w.sessions[target].Connection})
			return w.sendErr
		},
		Now: func() time.Time { return w.now },
	})
}

func (w *world) Find(name string) (Session, bool) {
	session, found := w.sessions[name]
	return session, found
}

func (w *world) Root(name string) string {
	if root, isChild := w.roots[name]; isChild {
		return root
	}
	return name
}

func (w *world) UseConnection(name, connection string) error {
	session := w.sessions[name]
	session.Connection = connection
	w.sessions[name] = session
	return nil
}

func (w *world) CheckHost(host string) error {
	if !w.hosts[host] {
		return errHost
	}
	return nil
}

func (w *world) CheckAccount(_ context.Context, opening Opening) error {
	w.checked = append(w.checked, opening)
	return w.accountErr
}

func (w *world) Open(_ context.Context, opening Opening) (string, error) {
	if w.openErr != nil {
		return "", w.openErr
	}
	w.opened = append(w.opened, opening)
	if !w.forgets {
		w.sessions[opening.Name] = Session{Name: opening.Name, Vendor: opening.Vendor, Language: i18n.English}
	}
	return "created " + opening.Name, nil
}

func (*world) RefusesAccount(err error) bool { return errors.Is(err, errAccount) }

func (w *world) untouched(t *testing.T) {
	t.Helper()
	if len(w.asked) != 0 || len(w.opened) != 0 || len(w.sent) != 0 {
		t.Fatalf("asked %v, opened %v, sent %v, want a refusal that does nothing", w.asked, w.opened, w.sent)
	}
}

func alpha() Session {
	return Session{Name: "alpha", Vendor: "banyan", Language: i18n.English}
}
