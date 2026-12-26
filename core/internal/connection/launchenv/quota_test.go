package launchenv_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/launchenv"
)

type quotaSpy struct {
	answer      launchenv.Standing
	calls       int
	token       string
	fingerprint string
}

func (q *quotaSpy) ask(_ context.Context, credential launchenv.Credential) launchenv.Standing {
	q.calls++
	q.token = credential.Getenv(backendfixture.TokenEnv)
	q.fingerprint = credential.Fingerprint
	return q.answer
}

func workLaunch() launchenv.Launch {
	return launchenv.Launch{Connection: workConnection, Person: authz.LocalPersonID}
}

func TestASpentTokenRefusesTheSessionWithItsRemedy(t *testing.T) {
	d := newDesk(t)
	d.declareWithToken(t, workConnection)
	quota := &quotaSpy{answer: launchenv.Spent}
	err := d.prepare(workLaunch()).RefuseToken(t.Context(), backendfixture.Kind, quota.ask)
	if !errors.Is(err, launchenv.ErrTokenExhausted) {
		t.Fatalf("err = %v, want the exhausted refusal", err)
	}
	if got := contracts.NoticeOf(err).Code; got != contracts.CodeAccountTokenExhausted {
		t.Fatalf("notice code = %v, want %v", got, contracts.CodeAccountTokenExhausted)
	}
	if quota.token != storedToken {
		t.Fatalf("the quota read ran with token %q, want the stored token", quota.token)
	}
	requireRemedy(t, err, workConnection, "herrscher connection default")
}

func TestARefusedTokenRefusesTheSessionWithItsRemedy(t *testing.T) {
	d := newDesk(t)
	d.declareWithToken(t, workConnection)
	quota := &quotaSpy{answer: launchenv.Refused}
	err := d.prepare(workLaunch()).RefuseToken(t.Context(), backendfixture.Kind, quota.ask)
	if !errors.Is(err, launchenv.ErrTokenRefused) {
		t.Fatalf("err = %v, want the refused token", err)
	}
	notice := contracts.NoticeOf(err)
	if notice.Code != contracts.CodeAccountTokenRefused {
		t.Fatalf("notice code = %v, want %v", notice.Code, contracts.CodeAccountTokenRefused)
	}
	if got := noticeText(t, notice, clitext.ParamCommand); got != "testbackend setup-token" {
		t.Fatalf("notice %s = %q, want the setup command", clitext.ParamCommand, got)
	}
	requireRemedy(t, err, workConnection, "testbackend setup-token", "herrscher connection add testbackend:work --token")
}

func requireRemedy(t *testing.T, err error, wanted ...string) {
	t.Helper()
	text := err.Error()
	for _, want := range wanted {
		if !strings.Contains(text, want) {
			t.Fatalf("err = %q, want %q in the remedy", text, want)
		}
	}
	if strings.Contains(text, storedToken) {
		t.Fatalf("err = %q, must not carry the token", text)
	}
}

func noticeText(t *testing.T, notice contracts.Notice, name string) string {
	t.Helper()
	for _, arg := range notice.Args {
		if text, isText := arg.Value().(string); isText && arg.Name() == name {
			return text
		}
	}
	t.Fatalf("the notice has no text argument %s", name)
	return ""
}

func TestATokenWithQuotaStartsTheSession(t *testing.T) {
	d := newDesk(t)
	d.declareWithToken(t, workConnection)
	quota := &quotaSpy{answer: launchenv.Open}
	if err := d.prepare(workLaunch()).RefuseToken(t.Context(), backendfixture.Kind, quota.ask); err != nil {
		t.Fatalf("err = %v, want the session to start", err)
	}
	if quota.calls != 1 {
		t.Fatalf("quota reads = %d, want the token read once", quota.calls)
	}
}

func TestABackendWithoutQuotaRefusesNothing(t *testing.T) {
	d := newDesk(t)
	d.declareWithToken(t, workConnection)
	holder := d.watchHolds(nil)
	if err := d.prepare(workLaunch()).RefuseToken(t.Context(), backendfixture.Kind, nil); err != nil {
		t.Fatalf("err = %v, want no refusal without a quota", err)
	}
	if holder.asked != 0 {
		t.Fatalf("holder asked %d times, want none", holder.asked)
	}
}

func TestTheQuotaNeverSeesTheDaemonEnvironment(t *testing.T) {
	d := newDesk(t)
	d.declareWithToken(t, workConnection)
	t.Setenv(backendfixture.TokenEnv, "daemon-own-token")
	t.Setenv("PATH_OF_THE_DAEMON", "daemon-value")
	quota := func(_ context.Context, credential launchenv.Credential) launchenv.Standing {
		if got := credential.Getenv(backendfixture.TokenEnv); got != storedToken {
			t.Errorf("the quota read saw %q, want the stored token only", got)
		}
		if got := credential.Getenv("PATH_OF_THE_DAEMON"); got != "" {
			t.Errorf("the quota read saw %q from the daemon environment, want nothing", got)
		}
		return launchenv.Spent
	}
	if err := d.prepare(workLaunch()).RefuseToken(t.Context(), backendfixture.Kind, quota); !errors.Is(err, launchenv.ErrTokenExhausted) {
		t.Fatalf("err = %v, want the stored token refused, not the daemon token", err)
	}
}

func TestALaunchThatRunsOnNoTokenSkipsTheQuota(t *testing.T) {
	cases := map[string]struct {
		launch launchenv.Launch
		stored bool
	}{
		"no stored token":  {launch: workLaunch()},
		"explicit account": {launch: launchenv.Launch{Connection: workConnection, Account: "perso", Person: authz.LocalPersonID}, stored: true},
		"other vendor":     {launch: launchenv.Launch{Connection: "cedar:work", Person: authz.LocalPersonID}, stored: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			d := newDesk(t)
			if tc.stored {
				d.declareWithToken(t, workConnection)
			}
			quota := &quotaSpy{answer: launchenv.Spent}
			if err := d.prepare(tc.launch).RefuseToken(t.Context(), backendfixture.Kind, quota.ask); err != nil {
				t.Fatalf("err = %v, want no refusal", err)
			}
			if quota.calls != 0 {
				t.Fatalf("quota reads = %d, want none", quota.calls)
			}
		})
	}
}

func TestARenewedTokenHasItsOwnFingerprint(t *testing.T) {
	const renewed = "herrscher-sentinel-testbackend-oauth-renewed"
	d := newDesk(t)
	d.declareWithToken(t, workConnection)
	quota := &quotaSpy{answer: launchenv.Refused}
	if err := d.prepare(workLaunch()).RefuseToken(t.Context(), backendfixture.Kind, quota.ask); !errors.Is(err, launchenv.ErrTokenRefused) {
		t.Fatalf("err = %v, want the refused token", err)
	}
	old := quota.fingerprint
	d.storeToken(t, workConnection, renewed)
	quota.answer = launchenv.Open
	if err := d.prepare(workLaunch()).RefuseToken(t.Context(), backendfixture.Kind, quota.ask); err != nil {
		t.Fatalf("err = %v, want the renewed token to start the session", err)
	}
	if quota.token != renewed || quota.fingerprint == old {
		t.Fatalf("token %q, fingerprint kept = %v; want the renewed token under a fingerprint of its own", quota.token, quota.fingerprint == old)
	}
	if strings.Contains(old, storedToken) || strings.Contains(quota.fingerprint, renewed) {
		t.Fatal("a fingerprint carries the token in clear")
	}
}

func TestTheQuotaIsNotAskedForAPersonTheTokenIsNotSharedWith(t *testing.T) {
	d := newDesk(t)
	d.declareWithToken(t, workConnection)
	quota := &quotaSpy{answer: launchenv.Open}
	launch := launchenv.Launch{Connection: workConnection, Session: "s1", Person: ana}
	if err := d.prepare(launch).RefuseToken(t.Context(), backendfixture.Kind, quota.ask); !errors.Is(err, connection.ErrNotShared) {
		t.Fatalf("err = %v, want connection.ErrNotShared", err)
	}
	if quota.calls != 0 {
		t.Fatal("the quota was read with a token the person holds no share of")
	}
}
