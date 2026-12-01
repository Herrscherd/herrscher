package manager

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const dormantBindCommand = "herrscher session gateways sleepy <kind>..."

func dormantHandler(t *testing.T, lang i18n.Language) (*Handler, *fakeSup, *state.State) {
	t.Helper()
	h, _, sup, _, _, st := newTestHandler(t, "category")
	h.SetLanguage(lang)
	if err := st.AddSession(state.Session{Name: "sleepy", ChannelID: "c1", Type: "text", Vendor: "claude", Cmd: "claude", ResumeToken: "old", Dormant: true}); err != nil {
		t.Fatal(err)
	}
	return h, sup, st
}

func requireDormantRefusal(t *testing.T, verb string, err error) {
	t.Helper()
	if !errors.Is(err, state.ErrSessionDormant) {
		t.Fatalf("session %s on a dormant session returned %v, want the dormant refusal", verb, err)
	}
	localized, ok := errors.AsType[*localizedError](err)
	if !ok || !strings.Contains(localized.text, dormantBindCommand) || !strings.Contains(err.Error(), dormantBindCommand) {
		t.Fatalf("session %s refusal reads %v, want it to name %q", verb, err, dormantBindCommand)
	}
}

func TestSessionResumeAndSwitchRefuseADormantSessionInEveryLanguage(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		h, sup, st := dormantHandler(t, lang)

		_, err := h.sessionResumeRun(context.Background(), args("name", "sleepy"))
		requireDormantRefusal(t, "resume", err)
		_, err = h.sessionSwitchRun(context.Background(), args("name", "sleepy", "vendor", "codex", "cmd", "codex"))
		requireDormantRefusal(t, "switch", err)

		if len(sup.started) != 0 || len(sup.stopped) != 0 {
			t.Fatalf("a refused dormant session was started %v and stopped %v", sup.started, sup.stopped)
		}
		if got, _ := st.FindSession("sleepy"); got.Vendor != "claude" || got.ResumeToken != "old" {
			t.Fatalf("a refused switch retargeted the dormant session: %+v", got)
		}
	}
}

func TestSessionListShowsADormantSessionAndHowToBindIt(t *testing.T) {
	for lang, marker := range map[i18n.Language]string{
		i18n.English: "[dormant: bind it with " + dormantBindCommand + "]",
		i18n.French:  "[dormante : liez-la avec " + dormantBindCommand + "]",
	} {
		h, _, _ := dormantHandler(t, lang)
		if out, err := cli.Plain(h.sessionListRun(context.Background(), args())); err != nil || !strings.Contains(out, marker) {
			t.Fatalf("session list in %s: out=%q err=%v, want the marker %q", lang, out, err, marker)
		}
	}

	h, _, _ := dormantHandler(t, i18n.English)
	out, err := cli.Plain(h.sessionListRun(context.Background(), contracts.Input{JSON: true}))
	if err != nil {
		t.Fatal(err)
	}
	var rows []sessionJSON
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Status != "dormant" {
		t.Fatalf("session list --json = %s, want the dormant status", out)
	}
}
