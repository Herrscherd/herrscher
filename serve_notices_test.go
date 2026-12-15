package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const hostileGateway = "parlour \x1b]0;pwn\a"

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
	cause  string
}

func TestGatewayNoticesEscapeTheFailureOfEveryState(t *testing.T) {
	status := fakeGatewayStatus{
		unconfigured: []string{hostileGateway},
		pending:      []string{hostileGateway},
		failures:     []string{hostileGateway},
		wait:         time.Second,
	}
	var got []emittedNotice
	gatewayNotices(context.Background(), status, func(key clitext.Key, params clitext.Params, cause string) {
		got = append(got, emittedNotice{key: key, params: params, cause: cause})
	})
	if len(got) != 3 {
		t.Fatalf("notices = %d, want 3 (skipped, retrying, unavailable)", len(got))
	}
	for _, notice := range got {
		if notice.cause != hostileGateway {
			t.Errorf("%s: cause = %q, want the gateway failure as cause", notice.key, notice.cause)
		}
		line := renderCausedLine(testMessages(), i18n.English, notice.key, notice.params, notice.cause)
		if strings.ContainsAny(line, "\x1b\a") {
			t.Errorf("%s: rendered %q, want no raw control", notice.key, line)
		}
	}
}

func TestGatewayRetryNoticeCarriesTheWaitBeside(t *testing.T) {
	status := fakeGatewayStatus{pending: []string{"parlour"}, wait: 3 * time.Second}
	var got []emittedNotice
	gatewayNotices(context.Background(), status, func(key clitext.Key, params clitext.Params, cause string) {
		got = append(got, emittedNotice{key: key, params: params, cause: cause})
	})
	if len(got) != 1 || got[0].params[clitext.ParamWait] != "3s" {
		t.Fatalf("notices = %+v, want one retry notice with the wait", got)
	}
}

func TestRenderKeepsHostileParamsOffTheTerminal(t *testing.T) {
	cases := []struct {
		key    clitext.Key
		params clitext.Params
	}{
		{clitext.ServeGatewaySkipped, nil},
		{clitext.ServeGatewayRetrying, clitext.Params{clitext.ParamWait: "1s"}},
		{clitext.ServeGatewayUnavailable, nil},
	}
	for _, c := range cases {
		key, params := c.key, c.params
		if _, err := testMessages().Text(i18n.English, key, clitext.Printable(params)); err != nil {
			t.Fatalf("%s: params rejected: %v", key, err)
		}
		text := renderCausedLine(testMessages(), i18n.English, key, params, hostileGateway)
		if strings.ContainsAny(text, "\x1b\a") {
			t.Errorf("%s: rendered %q, want no raw control", key, text)
		}
		if !strings.Contains(text, "parlour") {
			t.Errorf("%s: rendered %q, want the gateway name kept", key, text)
		}
	}
}
