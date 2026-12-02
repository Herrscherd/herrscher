package bridge

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func isolateBridgeConfig(t *testing.T, body string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	state := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", state)
	if err := os.WriteFile(filepath.Join(state, "config.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSkillSessionSurfacesAnInvalidContextDelta(t *testing.T) {
	isolateBridgeConfig(t, `{"contextDelta": {"enabled": "yes"}}`)
	eng, err := newSkillSession(plainBackend{}, t.TempDir(), nil).resolve()
	if eng != nil {
		t.Fatal("an invalid contextDelta must still disable the skills")
	}
	if _, ok := errors.AsType[config.SwitchValueError](err); !ok {
		t.Fatalf("err = %v, want the contextDelta error", err)
	}
}

func TestSkillSessionReportsNothingForAValidContextDelta(t *testing.T) {
	isolateBridgeConfig(t, `{"contextDelta": {"enabled": true}}`)
	eng, err := newSkillSession(plainBackend{}, t.TempDir(), nil).resolve()
	if err != nil || eng == nil {
		t.Fatalf("engine nil=%v, err = %v, want an engine and no error", eng == nil, err)
	}
}

func TestSkillConfigNoticeNeverNamesTheConfigPath(t *testing.T) {
	isolateBridgeConfig(t, `{"contextDelta": {"enabled": "yes"}}`)
	_, skillErr := newSkillSession(plainBackend{}, t.TempDir(), nil).resolve()
	sink := &recordSink{}
	if err := runOneTurn(context.Background(), sink, noticeBackend{}, nil, contracts.Event{T: eventwire.EventInput, Text: "go"}, &turnController{}, nil, affordances{skillErr: skillErr}, nil, i18n.English); err != nil {
		t.Fatalf("runOneTurn: %v", err)
	}
	reply := replyText(t, sink)
	if !strings.Contains(reply, "contextDelta.enabled") {
		t.Fatalf("reply = %q, want the notice", reply)
	}
	if strings.Contains(reply, config.DefaultPath()) {
		t.Fatalf("reply = %q, must not name the config path to the channel", reply)
	}
}

func TestAnUnreadableConfigIsAnnouncedInTheReplyWithoutItsPath(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{"en", i18n.English, "config.json cannot be read"},
		{"fr", i18n.French, "config.json illisible"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateBridgeConfig(t, `{not json`)
			_, skillErr := newSkillSession(plainBackend{}, t.TempDir(), nil).resolve()
			if !errors.Is(skillErr, errSkillsOff) {
				t.Fatalf("err = %v, want skills off", skillErr)
			}
			sink := &recordSink{}
			if err := runOneTurn(context.Background(), sink, noticeBackend{}, nil, contracts.Event{T: eventwire.EventInput, Text: "go"}, &turnController{}, nil, affordances{skillErr: skillErr}, nil, tc.lang); err != nil {
				t.Fatalf("runOneTurn: %v", err)
			}
			reply := replyText(t, sink)
			if !strings.HasPrefix(reply, errPrefix) || !strings.Contains(reply, tc.want) || !strings.HasSuffix(reply, "done") {
				t.Fatalf("reply = %q, want the unreadable config notice before the answer", reply)
			}
			if strings.Contains(reply, config.DefaultPath()) {
				t.Fatalf("reply = %q, must not name the config path to the channel", reply)
			}
		})
	}
}

func TestTurnReplyCarriesTheSkillConfigNotice(t *testing.T) {
	sink := &recordSink{}
	aff := affordances{skillErr: config.SwitchValueError{Key: config.ContextDeltaKey, Source: config.ContextDeltaFromConfig, Raw: `"yes"`}}
	if err := runOneTurn(context.Background(), sink, noticeBackend{}, nil, contracts.Event{T: eventwire.EventInput, Text: "go"}, &turnController{}, nil, aff, nil, i18n.English); err != nil {
		t.Fatalf("runOneTurn: %v", err)
	}
	reply := replyText(t, sink)
	if !strings.HasPrefix(reply, errPrefix) || !strings.Contains(reply, `not "yes"`) || !strings.HasSuffix(reply, "done") {
		t.Fatalf("reply = %q, want the notice before the answer", reply)
	}
}

func TestTurnReplyWithoutAConfigErrorIsUnchanged(t *testing.T) {
	sink := &recordSink{}
	if err := runOneTurn(context.Background(), sink, noticeBackend{}, nil, contracts.Event{T: eventwire.EventInput, Text: "go"}, &turnController{}, nil, affordances{}, nil, i18n.English); err != nil {
		t.Fatalf("runOneTurn: %v", err)
	}
	if reply := replyText(t, sink); reply != "done" {
		t.Fatalf("reply = %q, want the answer alone", reply)
	}
}

func replyText(t *testing.T, sink *recordSink) string {
	t.Helper()
	for index := range sink.events {
		if sink.events[index].T == eventwire.EventReply {
			return sink.events[index].Text
		}
	}
	t.Fatalf("events = %+v, want a reply", sink.events)
	return ""
}

type configFixingBackend struct {
	path  string
	calls int
}

func (b *configFixingBackend) Respond(context.Context, contracts.Prompt, func(contracts.BackendEvent)) (string, error) {
	b.calls++
	if b.calls == 1 {
		if err := os.WriteFile(b.path, []byte(`{"contextDelta": {"enabled": true}}`), 0o600); err != nil {
			return "", err
		}
	}
	return "done", nil
}

func (b *configFixingBackend) Close() error { return nil }

func TestHubNoticeClearsOnceTheConfigIsFixed(t *testing.T) {
	isolateBridgeConfig(t, `{"contextDelta": {"enabled": "yes"}}`)
	backend := &configFixingBackend{path: filepath.Join(os.Getenv("HERRSCHER_STATE_DIR"), "config.json")}
	in := make(chan contracts.Event, 2)
	in <- contracts.Event{T: eventwire.EventInput, Text: "go"}
	in <- contracts.Event{T: eventwire.EventInput, Text: "go"}
	close(in)
	sink := &recordSink{}
	runHubTurnsCtl(context.Background(), in, sink, backend, nil, &turnController{}, sessionAffordances(newSkillSession(backend, t.TempDir(), nil)), nil)
	replies := replyTexts(sink)
	if len(replies) != 2 {
		t.Fatalf("replies = %q, want two", replies)
	}
	if !strings.HasPrefix(replies[0], errPrefix) || !strings.Contains(replies[0], "contextDelta.enabled") {
		t.Fatalf("first reply = %q, want the notice while the config is invalid", replies[0])
	}
	if strings.Contains(replies[1], errPrefix) {
		t.Fatalf("second reply = %q, want no notice once the config is fixed", replies[1])
	}
}

func replyTexts(sink *recordSink) []string {
	var texts []string
	for index := range sink.events {
		if sink.events[index].T == eventwire.EventReply {
			texts = append(texts, sink.events[index].Text)
		}
	}
	return texts
}

func TestUnreadableConfigNoticeClearsOnceTheConfigIsFixed(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{"en", "config.json cannot be read"},
		{"fr", "config.json illisible"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateBridgeConfig(t, `{not json`)
			backend := &configFixingBackend{path: filepath.Join(os.Getenv("HERRSCHER_STATE_DIR"), "config.json")}
			in := make(chan contracts.Event, 3)
			in <- contracts.Event{T: eventwire.EventLanguage, Value: tc.name}
			in <- contracts.Event{T: eventwire.EventInput, Text: "go"}
			in <- contracts.Event{T: eventwire.EventInput, Text: "go"}
			close(in)
			sink := &recordSink{}
			runHubTurnsCtl(context.Background(), in, sink, backend, nil, &turnController{}, sessionAffordances(newSkillSession(backend, t.TempDir(), nil)), nil)
			replies := replyTexts(sink)
			if len(replies) != 2 {
				t.Fatalf("replies = %q, want two", replies)
			}
			if !strings.HasPrefix(replies[0], errPrefix) || !strings.Contains(replies[0], tc.want) {
				t.Fatalf("first reply = %q, want the unreadable config notice", replies[0])
			}
			if replies[1] != "done" {
				t.Fatalf("second reply = %q, want the answer alone once the config is fixed", replies[1])
			}
		})
	}
}
