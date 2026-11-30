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

func TestNewSkillEngineSurfacesAnInvalidContextDelta(t *testing.T) {
	isolateBridgeConfig(t, `{"contextDelta": {"enabled": "yes"}}`)
	eng, err := newSkillEngine(plainBackend{})
	if eng != nil {
		t.Fatal("an invalid contextDelta must still disable the skills")
	}
	if _, ok := errors.AsType[config.ContextDeltaValueError](err); !ok {
		t.Fatalf("err = %v, want the contextDelta error", err)
	}
}

func TestNewSkillEngineReportsNothingForAValidContextDelta(t *testing.T) {
	isolateBridgeConfig(t, `{"contextDelta": {"enabled": true}}`)
	eng, err := newSkillEngine(plainBackend{})
	if err != nil || eng == nil {
		t.Fatalf("engine nil=%v, err = %v, want an engine and no error", eng == nil, err)
	}
}

func TestSkillConfigNoticeNeverNamesTheConfigPath(t *testing.T) {
	isolateBridgeConfig(t, `{"contextDelta": {"enabled": "yes"}}`)
	_, skillErr := newSkillEngine(plainBackend{})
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

func TestTurnReplyCarriesTheSkillConfigNotice(t *testing.T) {
	sink := &recordSink{}
	aff := affordances{skillErr: config.ContextDeltaValueError{Source: config.ContextDeltaFromConfig, Raw: `"yes"`}}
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
