package bridge

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/config"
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

func TestSkillSessionKeepsItsSkillsBesideAContextDeltaReadAsOff(t *testing.T) {
	for _, body := range []string{`{"contextDelta": {"enabled": true}}`, `{"contextDelta": {"enabled": "yes"}}`} {
		isolateBridgeConfig(t, body)
		eng, err := testSkillSession(testLogger(), plainBackend{}, t.TempDir()).resolve()
		if err != nil || eng == nil {
			t.Fatalf("%s: engine nil=%v, err = %v, want an engine and no error", body, eng == nil, err)
		}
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
			_, skillErr := testSkillSession(testLogger(), plainBackend{}, t.TempDir()).resolve()
			if !errors.Is(skillErr, errSkillsOff) {
				t.Fatalf("err = %v, want skills off", skillErr)
			}
			sink := &recordSink{}
			if err := runOneTurn(context.Background(), sink, noticeBackend{}, nil, contracts.Event{Body: contracts.InputEvent{Text: "go"}}, contracts.InputEvent{Text: "go"}, &turnController{}, nil, affordances{log: testLogger(), messages: testMessages(), skillErr: skillErr}, nil, tc.lang); err != nil {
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

func TestTurnReplyWithoutAConfigErrorIsUnchanged(t *testing.T) {
	sink := &recordSink{}
	if err := runOneTurn(context.Background(), sink, noticeBackend{}, nil, contracts.Event{Body: contracts.InputEvent{Text: "go"}}, contracts.InputEvent{Text: "go"}, &turnController{}, nil, affordances{log: testLogger(), messages: testMessages()}, nil, i18n.English); err != nil {
		t.Fatalf("runOneTurn: %v", err)
	}
	if reply := replyText(t, sink); reply != "done" {
		t.Fatalf("reply = %q, want the answer alone", reply)
	}
}

func replyText(t *testing.T, sink *recordSink) string {
	t.Helper()
	for index := range sink.events {
		if sink.events[index].Body.Type() == contracts.EventReply {
			return textOf(sink.events[index])
		}
	}
	t.Fatalf("events = %+v, want a reply", sink.events)
	return ""
}

type configFixingBackend struct {
	path  string
	calls int
}

func (b *configFixingBackend) Respond(context.Context, contracts.Prompt, func(backend.Event)) (string, error) {
	b.calls++
	if b.calls == 1 {
		if err := os.WriteFile(b.path, []byte(`{"contextDelta": {"enabled": true}}`), 0o600); err != nil {
			return "", err
		}
	}
	return "done", nil
}

func (b *configFixingBackend) Close() error { return nil }

func replyTexts(sink *recordSink) []string {
	var texts []string
	for index := range sink.events {
		if sink.events[index].Body.Type() == contracts.EventReply {
			texts = append(texts, textOf(sink.events[index]))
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
			engine := &configFixingBackend{path: filepath.Join(os.Getenv("HERRSCHER_STATE_DIR"), "config.json")}
			in := make(chan contracts.Event, 3)
			in <- contracts.Event{Body: contracts.LanguageEvent{Language: tc.name}}
			in <- contracts.Event{Body: contracts.InputEvent{Text: "go"}}
			in <- contracts.Event{Body: contracts.InputEvent{Text: "go"}}
			close(in)
			sink := &recordSink{}
			runHubTurnsCtl(context.Background(), in, sink, engine, nil, &turnController{}, sessionAffordances(testSkillSession(testLogger(), engine, t.TempDir())), nil)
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
