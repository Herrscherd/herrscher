package handover

import (
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/roster"
)

func TestTheBriefIsTheFirstMessageOfTheNewSession(t *testing.T) {
	for who, caller := range map[string]string{"a person": "", "the source": "alpha", "another session": "gamma"} {
		t.Run(who, func(t *testing.T) {
			w := newWorld(alpha())
			done, err := w.desk().HandOver(t.Context(), Order{Caller: caller, Source: "alpha", Target: "beta"})
			if err != nil {
				t.Fatal(err)
			}
			if want := (Handover{Opened: "created beta", Brief: "BRIEF of alpha"}); done != want {
				t.Fatalf("handover = %+v, want %+v", done, want)
			}
			want := []sentMessage{{target: "beta", from: "alpha", text: "[Handover from session alpha]\n\nBRIEF of alpha"}}
			if !slices.Equal(w.sent, want) {
				t.Fatalf("sent = %+v, want %+v", w.sent, want)
			}
		})
	}
}

func TestTheNewSessionOpensAsOrdered(t *testing.T) {
	elsewhere := Destination{Project: "site", Model: "m1", Vendor: "cedar", Host: "spare", Under: "cat"}
	for name, tc := range map[string]struct {
		order Order
		want  Opening
	}{
		"on the account of the source": {
			Order{Source: "alpha", Target: "beta"},
			Opening{Name: "beta", Account: "work"},
		},
		"where the person says": {
			Order{Source: "alpha", Target: "beta", Destination: elsewhere},
			Opening{Name: "beta", Account: "work", Destination: elsewhere},
		},
		"on a channel": {
			Order{Source: "alpha", Target: "beta", Destination: Destination{Channel: "123"}},
			Opening{Name: "beta", Account: "work", Destination: Destination{Channel: "123"}},
		},
		"on a chosen account": {
			Order{Source: "alpha", Target: "beta", Account: "other", AccountChosen: true},
			Opening{Name: "beta", Account: "other"},
		},
		"without the account of the source": {
			Order{Source: "alpha", Target: "beta", AccountChosen: true},
			Opening{Name: "beta"},
		},
		"under the source when a session asks": {
			Order{Caller: "gamma", Source: "alpha", Target: "beta", Destination: Destination{Model: "m1"}},
			Opening{Name: "beta", Account: "work", Parent: "alpha", Destination: Destination{Model: "m1"}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			source := alpha()
			source.Account = "work"
			w := newWorld(source)
			done, err := w.desk().HandOver(t.Context(), tc.order)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(w.opened, []Opening{tc.want}) || done.Account != tc.want.Account {
				t.Fatalf("opened = %+v on account %q, want %+v", w.opened, done.Account, tc.want)
			}
			if !slices.Equal(w.checked, []Opening{tc.want}) {
				t.Fatalf("account checked for %+v, want %+v", w.checked, tc.want)
			}
		})
	}
}

func TestAnOrderIsRefusedBeforeTheBrief(t *testing.T) {
	missing := &roster.NotFoundError{Name: "ghost"}
	for name, tc := range map[string]struct {
		order Order
		want  error
	}{
		"two places":                    {Order{Source: "alpha", Destination: Destination{Under: "cat", Channel: "123"}}, ErrTwoPlaces},
		"a session chooses a category":  {Order{Caller: "alpha", Source: "alpha", Destination: Destination{Under: "cat"}}, ErrAgentPlace},
		"a session chooses a channel":   {Order{Caller: "alpha", Source: "alpha", Destination: Destination{Channel: "123"}}, ErrAgentPlace},
		"a session chooses a machine":   {Order{Caller: "alpha", Source: "alpha", Destination: Destination{Host: "spare"}}, ErrAgentHost},
		"an unknown machine":            {Order{Source: "alpha", Destination: Destination{Host: "nowhere"}}, errHost},
		"no source":                     {Order{}, ErrNoSource},
		"a source nobody recorded":      {Order{Source: "ghost"}, missing},
		"an unknown machine, no source": {Order{Destination: Destination{Host: "nowhere"}}, errHost},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(alpha())
			tc.order.Target = "beta"
			_, err := w.desk().HandOver(t.Context(), tc.order)
			if absent, isMissing := errors.AsType[*roster.NotFoundError](err); isMissing && *absent == *missing {
				err = missing
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			w.untouched(t)
		})
	}
}

type refusedAccount struct {
	account   string
	order     Order
	refusal   error
	inherited bool
}

func (r refusedAccount) check(t *testing.T, refuse func(w *world, refusal error)) {
	t.Helper()
	source := alpha()
	source.Account = r.account
	w := newWorld(source)
	refuse(w, r.refusal)
	order := r.order
	order.Source, order.Target = "alpha", "beta"
	_, err := w.desk().HandOver(t.Context(), order)
	if !errors.Is(err, r.refusal) || len(w.opened) != 0 || len(w.sent) != 0 {
		t.Fatalf("err = %v, opened %v, sent %v, want the refusal kept and nothing opened", err, w.opened, w.sent)
	}
	explained, inherited := errors.AsType[*InheritedAccountError](err)
	if inherited != r.inherited {
		t.Fatalf("err = %v, inherited = %v, want %v", err, inherited, r.inherited)
	}
	if inherited && (explained.Account != r.account || explained.Order != order) {
		t.Fatalf("explained = %+v, want account %q and the order", explained, r.account)
	}
	if w.accountErr != nil {
		w.untouched(t)
	}
}

func TestARefusedAccountSaysItWasInherited(t *testing.T) {
	for name, refused := range map[string]refusedAccount{
		"from the source":          {"work", Order{}, errAccount, true},
		"asked by a session":       {"work", Order{Caller: "alpha"}, errAccount, true},
		"chosen by the person":     {"work", Order{Account: "work", AccountChosen: true}, errAccount, false},
		"no account to inherit":    {"", Order{}, errAccount, false},
		"refused for another fact": {"work", Order{}, errDisk, false},
	} {
		t.Run(name+" before the brief", func(t *testing.T) {
			refused.check(t, func(w *world, refusal error) { w.accountErr = refusal })
		})
		t.Run(name+" at the opening", func(t *testing.T) {
			refused.check(t, func(w *world, refusal error) { w.openErr = refusal })
		})
	}
}

func TestTheConnectionOfTheSourceIsKeptBeforeTheBriefIsSent(t *testing.T) {
	for name, tc := range map[string]struct {
		connection string
		vendor     string
		want       string
	}{
		"on the same vendor":           {"banyan:work", "banyan", "banyan:work"},
		"not on another vendor":        {"banyan:work", "cedar", ""},
		"nothing to keep on a default": {"", "banyan", ""},
	} {
		t.Run(name, func(t *testing.T) {
			source := alpha()
			source.Connection = tc.connection
			w := newWorld(source)
			order := Order{Source: "alpha", Target: "beta", Destination: Destination{Vendor: tc.vendor}}
			if _, err := w.desk().HandOver(t.Context(), order); err != nil {
				t.Fatal(err)
			}
			if len(w.sent) != 1 || w.sent[0].connection != tc.want {
				t.Fatalf("sent = %+v, want connection %q in place when the brief leaves", w.sent, tc.want)
			}
		})
	}
}

func TestAHandoverStopsWhereItFails(t *testing.T) {
	t.Run("no brief", func(t *testing.T) {
		w := newWorld(alpha())
		w.brief = func(string) (string, error) { return "", errDisk }
		_, err := w.desk().HandOver(t.Context(), Order{Source: "alpha", Target: "beta"})
		unwritten, found := errors.AsType[*BriefError](err)
		if !found || unwritten.Source != "alpha" || !errors.Is(err, errDisk) || len(w.opened) != 0 {
			t.Fatalf("err = %v, opened = %v, want a BriefError of alpha that opens nothing", err, w.opened)
		}
	})
	t.Run("the new session is not recorded", func(t *testing.T) {
		w := newWorld(alpha())
		w.forgets = true
		_, err := w.desk().HandOver(t.Context(), Order{Source: "alpha", Target: "beta"})
		if missing, found := errors.AsType[*roster.NotFoundError](err); !found || missing.Name != "beta" || len(w.sent) != 0 {
			t.Fatalf("err = %v, sent = %v, want beta missing and nothing sent", err, w.sent)
		}
	})
	t.Run("the brief does not arrive", func(t *testing.T) {
		w := newWorld(alpha())
		w.sendErr = errDisk
		_, err := w.desk().HandOver(t.Context(), Order{Source: "alpha", Target: "beta"})
		if lost, found := errors.AsType[*UndeliveredError](err); !found || lost.Target != "beta" || !errors.Is(err, errDisk) {
			t.Fatalf("err = %v, want an UndeliveredError for beta", err)
		}
	})
}
