package hosted

import (
	"context"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

const testFamily = "alpha"

type spoken struct {
	session string
	notice  contracts.Notice
}

type fakeVoice struct {
	reached []string
	told    []spoken
	asked   []spoken
	raised  []spoken
	kept    []contracts.Notice
	unheard error
}

func (v *fakeVoice) Reaches(session string) bool { return slices.Contains(v.reached, session) }

func (*fakeVoice) Language(string) i18n.Language { return i18n.French }

func (v *fakeVoice) Tell(_ context.Context, session string, notice contracts.Notice) {
	v.told = append(v.told, spoken{session: session, notice: notice})
}

func (v *fakeVoice) Ask(session string, notice contracts.Notice) error {
	v.asked = append(v.asked, spoken{session: session, notice: notice})
	return v.unheard
}

func (v *fakeVoice) Raise(sessions func() []string, notice contracts.Notice) {
	v.kept = append(v.kept, notice)
	for _, session := range sessions() {
		v.raised = append(v.raised, spoken{session: session, notice: notice})
	}
}

type fakePosts struct {
	posted    bool
	failure   error
	reminded  []spoken
	links     []spoken
	left      []LeftReminder
	leftError error
	undrawn   bool
}

func (p *fakePosts) Ready() error { return p.failure }

func (p *fakePosts) Link(_ context.Context, session string, notice contracts.Notice) (connectors.Withdrawal, error) {
	p.links = append(p.links, spoken{session: session, notice: notice})
	return withdrawn, p.failure
}

func (p *fakePosts) Remind(_ context.Context, session string, _ connectors.ReminderKey, notice contracts.Notice) (connectors.Withdrawal, bool, error) {
	p.reminded = append(p.reminded, spoken{session: session, notice: notice})
	return withdrawn, p.posted, p.failure
}

func (*fakePosts) Withdrawal(connectors.ReminderKey, Gateways) connectors.Withdrawal {
	return withdrawn
}

func (p *fakePosts) TakeBackLeft(_ context.Context, _ Gateways, undrawn func()) ([]LeftReminder, error) {
	if p.undrawn {
		undrawn()
	}
	return p.left, p.leftError
}

func withdrawn(context.Context) bool { return true }

func refusedWithdrawal(context.Context) bool { return false }

type testedFamily struct {
	*Family

	voice     *fakeVoice
	posts     *fakePosts
	reminders *connectors.Reminders
}

func familyReaching(t *testing.T, stored []string, reached ...string) testedFamily {
	t.Helper()
	fake := connectorstest.New(t, testFamily)
	return familyOver(connectors.NewService(connectors.Open(t.TempDir(), testFamily), fake.Connector()), stored, reached...)
}

func familyOver(service connectors.Service, stored []string, reached ...string) testedFamily {
	tested := testedFamily{voice: &fakeVoice{reached: reached}, posts: &fakePosts{posted: true}, reminders: connectors.NewReminders()}
	tested.Family = NewFamily(Needs{
		Service:   service,
		Voice:     tested.voice,
		Posts:     tested.posts,
		Reminders: tested.reminders,
		Sessions:  func() []string { return stored },
		Texts:     frenchTexts,
		TerminalAdd: func(family string, request connectors.AddRequest) string {
			return family + " add " + request.Name.String()
		},
	})
	return tested
}

func frenchTexts(lang i18n.Language) func(key string, params map[string]any) string {
	return func(key string, _ map[string]any) string { return lang.String() + ":" + key }
}

func argOf(notice contracts.Notice, name string) any {
	for _, arg := range notice.Args {
		if arg.Name() == name {
			return arg.Value()
		}
	}
	return nil
}
