package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const hostileGateway = "discord \x1b]0;pwn\a"

type fakeGatewayStatus struct {
	unconfigured []string
	pending      []string
	failures     []string
	wait         time.Duration
}

func (f fakeGatewayStatus) Unconfigured() []string { return f.unconfigured }

func (f fakeGatewayStatus) Failures() []string { return f.failures }

func (f fakeGatewayStatus) Refused() []string { return nil }

func (f fakeGatewayStatus) AwaitPending(_ context.Context, _ time.Duration, note func([]string, time.Duration)) int {
	note(f.pending, f.wait)
	return len(f.pending)
}

type emittedNotice struct {
	key    clitext.Key
	params clitext.Params
}

func TestGatewayNoticesEscapeTheFailureOfEveryState(t *testing.T) {
	status := fakeGatewayStatus{
		unconfigured: []string{hostileGateway},
		pending:      []string{hostileGateway},
		failures:     []string{hostileGateway},
		wait:         time.Second,
	}
	var got []emittedNotice
	gatewayNotices(context.Background(), status, func(key clitext.Key, params clitext.Params) {
		got = append(got, emittedNotice{key: key, params: params})
	})
	if len(got) != 3 {
		t.Fatalf("notices = %d, want 3 (skipped, retrying, unavailable)", len(got))
	}
	want := termpaint.Escape(hostileGateway).String()
	for _, notice := range got {
		if notice.params[clitext.ParamFailure] != want {
			t.Errorf("%s: failure param = %v, want %q", notice.key, notice.params[clitext.ParamFailure], want)
		}
	}
}

func TestGatewayRetryNoticeCarriesTheWaitBeside(t *testing.T) {
	status := fakeGatewayStatus{pending: []string{"discord"}, wait: 3 * time.Second}
	var got []emittedNotice
	gatewayNotices(context.Background(), status, func(key clitext.Key, params clitext.Params) {
		got = append(got, emittedNotice{key: key, params: params})
	})
	if len(got) != 1 || got[0].params[clitext.ParamWait] != "3s" {
		t.Fatalf("notices = %+v, want one retry notice with the wait", got)
	}
}

func TestAttachFailureParamsEscapeTheError(t *testing.T) {
	hostile := errors.New("attache \x1b]0;pwn\a refusée")
	params := attachFailureParams(clitext.NewMessages(), host.NewMessages(), i18n.English, hostile)
	want := termpaint.Escape(host.NewMessages().Localize(clitext.NewMessages(), i18n.English, hostile).Error()).String()
	if params[clitext.ParamErr] != want {
		t.Fatalf("error param = %v, want %q", params[clitext.ParamErr], want)
	}
}

func TestRenderKeepsHostileParamsOffTheTerminal(t *testing.T) {
	cases := []struct {
		key    clitext.Key
		params clitext.Params
	}{
		{clitext.ServeGatewaySkipped, clitext.Params{clitext.ParamFailure: hostileGateway}},
		{clitext.ServeGatewayRetrying, clitext.Params{clitext.ParamFailure: hostileGateway, clitext.ParamWait: "1s"}},
		{clitext.ServeGatewayUnavailable, clitext.Params{clitext.ParamFailure: hostileGateway}},
		{clitext.ServeAttachFailed, clitext.Params{clitext.ParamErr: hostileGateway}},
	}
	for _, c := range cases {
		key, params := c.key, c.params
		if _, err := testMessages().Text(i18n.English, key, clitext.Printable(params)); err != nil {
			t.Fatalf("%s: params rejected: %v", key, err)
		}
		text := render(testMessages(), i18n.English, key, params)
		if strings.ContainsAny(text, "\x1b\a") {
			t.Errorf("%s: rendered %q, want no raw control", key, text)
		}
		if !strings.Contains(text, "discord") {
			t.Errorf("%s: rendered %q, want the gateway name kept", key, text)
		}
	}
}
