package handovercmd

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/session/handover"
)

var errRefused = errors.New("a refusal of the machine")

func TestTheCommandAsksForTheHandoverItReads(t *testing.T) {
	for name, tc := range map[string]struct {
		caller string
		args   []string
		want   handover.Order
	}{
		"from a named session": {
			"",
			[]string{"--name", " alpha ", "--to", " beta "},
			handover.Order{Source: "alpha", Target: "beta"},
		},
		"from the session that calls": {
			"alpha",
			[]string{"--to", "beta"},
			handover.Order{Caller: "alpha", Source: "alpha", Target: "beta"},
		},
		"from a session named by another": {
			"gamma",
			[]string{"--name", "alpha", "--to", "beta"},
			handover.Order{Caller: "gamma", Source: "alpha", Target: "beta"},
		},
		"with every choice": {
			"",
			[]string{
				"--name", "alpha", "--to", "beta", "--project", "site", "--model", "m1", "--vendor", "cedar",
				"--host", "spare", "--account", "work", "--under", "cat", "--channel-id", "123",
			},
			handover.Order{
				Source: "alpha", Target: "beta", Account: "work", AccountChosen: true,
				Destination: handover.Destination{Project: "site", Model: "m1", Vendor: "cedar", Host: "spare", Under: "cat", Channel: "123"},
			},
		},
		"without an account on purpose": {
			"",
			[]string{"--name", "alpha", "--to", "beta", "--account", ""},
			handover.Order{Source: "alpha", Target: "beta", AccountChosen: true},
		},
	} {
		t.Run(name, func(t *testing.T) {
			desk := &askedDesk{}
			if _, err := handoff(t, desk, i18n.English, tc.caller, tc.args...); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(desk.asked, []handover.Order{tc.want}) {
				t.Fatalf("asked = %+v, want one %+v", desk.asked, tc.want)
			}
			if desk.remaining <= limit-time.Minute || desk.remaining > limit {
				t.Fatalf("the desk had %v, want the limit of %v", desk.remaining, limit)
			}
		})
	}
}

func TestWithoutATargetTheCommandPointsToTheRunningSession(t *testing.T) {
	const rest = " is already running, and its bound gateways share the same conversation. To find it, run `herrscher session list`. " +
		"For a new session with a brief of this conversation, pass --to <name>."
	for args, want := range map[string]string{
		"--name=alpha": "Nothing was created: session alpha" + rest,
		"--name=":      "Nothing was created: the session" + rest,
	} {
		t.Run(args, func(t *testing.T) {
			desk := &askedDesk{}
			text, err := handoff(t, desk, i18n.English, "", args)
			if err != nil || strings.TrimSpace(text) != want {
				t.Fatalf("answer = %q, %v, want %q", text, err, want)
			}
			if len(desk.asked) != 0 {
				t.Fatalf("asked = %+v, want nothing created", desk.asked)
			}
		})
	}
}

func TestTheReportNamesTheAccountAndShowsTheBrief(t *testing.T) {
	for name, tc := range map[string]struct {
		account string
		want    string
	}{
		"an account":         {"work", "Session beta created from alpha with account work, brief sent as its first message.\n\ncreated beta\n\nBrief:\nBRIEF"},
		"the vendor default": {"", "Session beta created from alpha with account the vendor default, brief sent as its first message.\n\ncreated beta\n\nBrief:\nBRIEF"},
	} {
		t.Run(name, func(t *testing.T) {
			desk := &askedDesk{done: handover.Handover{Account: tc.account, Opened: "created beta\n", Brief: "\nBRIEF\n"}}
			text, err := handoff(t, desk, i18n.English, "", "--name", "alpha", "--to", "beta")
			if err != nil || strings.TrimSpace(text) != tc.want {
				t.Fatalf("answer = %q, %v, want %q", text, err, tc.want)
			}
		})
	}
}

func TestTheReportSpeaksTheLanguageOfTheSession(t *testing.T) {
	desk := &askedDesk{done: handover.Handover{Opened: "created beta", Brief: "BRIEF"}}
	english, err := handoff(t, desk, i18n.English, "", "--name", "alpha", "--to", "beta")
	if err != nil {
		t.Fatal(err)
	}
	french, err := handoff(t, desk, i18n.French, "", "--name", "alpha", "--to", "beta")
	if err != nil || french == english {
		t.Fatalf("answer = %q, %v, want the French report", french, err)
	}
}

func TestAFailedHandoverSaysHowFarItWent(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"no brief":       {&handover.BriefError{Source: "alpha", Cause: errRefused}, `the brief from "alpha"`},
		"not delivered":  {&handover.UndeliveredError{Target: "beta", Cause: errRefused}, `session "beta" was created but the brief did not reach it`},
		"something else": {errRefused, errRefused.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := handoff(t, &askedDesk{err: tc.err}, i18n.English, "", "--name", "alpha", "--to", "beta")
			if err == nil || !strings.Contains(err.Error(), tc.want) || !errors.Is(err, errRefused) {
				t.Fatalf("err = %v, want %q with its cause", err, tc.want)
			}
		})
	}
}

func TestARefusedInheritedAccountGivesTheCommandToRetry(t *testing.T) {
	for name, tc := range map[string]struct {
		to    handover.Destination
		named string
		want  string
	}{
		"on a vendor": {
			handover.Destination{Vendor: "banyan"},
			"beta",
			`herrscher session handoff --name alpha --to beta --vendor banyan --account ""`,
		},
		"with every parameter": {
			handover.Destination{Project: "my proj", Model: "m-1", Vendor: "banyan", Host: "spare", Under: "cat1"},
			"beta",
			`herrscher session handoff --name alpha --to beta --project 'my proj' --model m-1 --vendor banyan --host spare --under cat1 --account ""`,
		},
		"on a channel": {
			handover.Destination{Channel: "123"},
			"beta",
			`herrscher session handoff --name alpha --to beta --channel-id 123 --account ""`,
		},
		"with values that look like flags": {
			handover.Destination{Model: "--m"},
			"--x",
			`herrscher session handoff --name alpha --to=--x --model=--m --account ""`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			refused := handover.Order{Source: "alpha", Target: tc.named, Destination: tc.to}
			desk := &askedDesk{err: &handover.InheritedAccountError{Order: refused, Account: "work", Cause: errRefused}}
			_, err := handoff(t, desk, i18n.English, "", "--name", "alpha", "--to", "beta")
			want := fmt.Sprintf("the account %q inherited from session %q is refused for the new session, so retry with `%s`", "work", "alpha", tc.want)
			if err == nil || !strings.Contains(err.Error(), want) || !errors.Is(err, errRefused) {
				t.Fatalf("err = %v, want %q with its cause", err, want)
			}
		})
	}
}

func TestTheRetryCommandAsksForTheSameHandoverWithoutTheAccount(t *testing.T) {
	refused := handover.Order{
		Source: "alpha", Target: "--x",
		Destination: handover.Destination{Project: "site", Model: "--m", Vendor: "banyan", Host: "spare", Under: "cat"},
	}
	argv := strings.Fields(strings.ReplaceAll(retryWithoutAccount(refused), `""`, ""))[1:]
	desk := &askedDesk{}
	if _, err := dispatch(t, desk, i18n.English, "", append(argv, "")); err != nil {
		t.Fatal(err)
	}
	want := refused
	want.AccountChosen = true
	if !slices.Equal(desk.asked, []handover.Order{want}) {
		t.Fatalf("asked = %+v, want %+v", desk.asked, want)
	}
}
