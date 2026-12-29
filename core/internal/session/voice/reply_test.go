package voice

import (
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/outbox"
)

func lastReply() contracts.Event {
	return contracts.Event{Body: contracts.ReplyEvent{Text: "hello"}}
}

func TestAReplyIsShownBeforeItsFilesAreSent(t *testing.T) {
	root := t.TempDir()
	gateway := newFileScreen()
	voice := voiceIn(t, setting{gateways: []contracts.Gateway{gateway}, root: root})

	voice.Reply(t.Context(), lastReply(), frameWithPicture(t, root))

	if !slices.Equal(gateway.calls, []string{"emit", "send"}) {
		t.Fatalf("calls = %q, want the reply shown before its files", gateway.calls)
	}
	if !slices.Equal(gateway.texts, []string{""}) || !slices.Equal(gateway.names, []string{"a.png"}) {
		t.Fatalf("sent texts %q and files %q, want the picture alone", gateway.texts, gateway.names)
	}
	text := eventview.Of(gateway.events[0]).Text
	if !strings.HasPrefix(text, "hello") || !strings.Contains(text, "big.bin") || strings.Contains(text, "a.png") {
		t.Fatalf("reply %q, want the reply and the name of the refused file only", text)
	}
}

func TestAReplyNamesTheFilesThatNoGatewayTakes(t *testing.T) {
	root := t.TempDir()
	gateway := &screen{kind: "oak"}
	voice := voiceIn(t, setting{gateways: []contracts.Gateway{gateway}, root: root})
	frame := frameWithPicture(t, root)

	shown := voice.Reply(t.Context(), lastReply(), frame)

	if len(gateway.events) != 1 || len(voice.published) != 1 {
		t.Fatalf("showed %d and published %d replies, want one of each", len(gateway.events), len(voice.published))
	}
	for name, text := range map[string]string{"returned": eventview.Of(shown).Text, "shown": eventview.Of(gateway.events[0]).Text, "published": eventview.Of(voice.published[0]).Text} {
		requireNamesWithoutPath(t, name, text, frame)
	}
}

func TestAReplySaidElsewhereNamesTheFilesThatStayBehind(t *testing.T) {
	root := t.TempDir()
	gateway := newFileScreen()
	voice := voiceIn(t, setting{gateways: []contracts.Gateway{gateway}, root: root})
	frame := frameWithPicture(t, root)
	voice.Answer(fromElsewhere())

	shown := voice.Reply(t.Context(), lastReply(), frame)

	if len(gateway.calls) != 0 {
		t.Fatalf("the gateway got %q, want nothing of a reply said elsewhere", gateway.calls)
	}
	if len(voice.published) != 1 || eventview.Of(voice.published[0]).Text != eventview.Of(shown).Text {
		t.Fatalf("published %+v, want the reply as returned", voice.published)
	}
	requireNamesWithoutPath(t, "published", eventview.Of(shown).Text, frame)
}

func TestAReplySaidElsewhereWithoutFilesIsUnchanged(t *testing.T) {
	voice := voiceTo(t, newFileScreen())
	voice.Answer(fromElsewhere())

	if shown := voice.Reply(t.Context(), lastReply(), outbox.Frame{}); eventview.Of(shown).Text != "hello" {
		t.Fatalf("reply %q, want it unchanged", eventview.Of(shown).Text)
	}
}

func TestAReplyChecksItsFilesAgainBeforeItSendsThem(t *testing.T) {
	root := t.TempDir()
	gateway := newFileScreen()
	voice := voiceIn(t, setting{gateways: []contracts.Gateway{gateway}, root: root})
	frame := frameWithPicture(t, root)
	swapForALinkOutside(t, frame.Files[0].Path)

	voice.Reply(t.Context(), lastReply(), frame)

	if len(gateway.names) != 0 {
		t.Fatalf("sent %q, want the file swapped for a link refused", gateway.names)
	}
	if !strings.Contains(eventview.Of(gateway.events[0]).Text, "a.png") {
		t.Fatalf("reply %q does not name the refused file", eventview.Of(gateway.events[0]).Text)
	}
}

func TestFilesThatAGatewayDoesNotTakeAreNamedInAStatus(t *testing.T) {
	root := t.TempDir()
	gateway := newFileScreen()
	gateway.fault = errors.New("gateway down")
	voice := voiceIn(t, setting{gateways: []contracts.Gateway{gateway}, root: root})
	frame := frameWithPicture(t, root)

	voice.Reply(t.Context(), lastReply(), frame)

	last := gateway.events[len(gateway.events)-1]
	if last.Body.Type() != contracts.EventStatus || !strings.Contains(eventview.Of(last).Text, "a.png") || strings.Contains(eventview.Of(last).Text, frame.Dir) {
		t.Fatalf("last event %+v, want a status that names a.png without its path", last)
	}
}

func TestQuietHoursHoldWhatTheHostSaysOfTheFiles(t *testing.T) {
	root := t.TempDir()
	gateway := newFileScreen()
	gateway.fault = errors.New("gateway down")
	voice := voiceIn(t, setting{gateways: []contracts.Gateway{gateway}, root: root, quiet: true})

	voice.Reply(t.Context(), lastReply(), frameWithPicture(t, root))

	if len(gateway.events) != 1 || eventview.Of(gateway.events[0]).Text != "hello" {
		t.Fatalf("the gateway got %+v during the quiet hours, want the bare reply", gateway.events)
	}
	if !strings.Contains(eventview.Of(voice.published[0]).Text, "big.bin") {
		t.Fatalf("published %q, want the refused file named: a publication is never held", eventview.Of(voice.published[0]).Text)
	}
}

func requireNamesWithoutPath(t *testing.T, where, text string, frame outbox.Frame) {
	t.Helper()
	if strings.Count(text, "hello") != 1 || !strings.Contains(text, "a.png") || !strings.Contains(text, "big.bin") {
		t.Fatalf("%s text %q, want the reply once with the names of both files", where, text)
	}
	if strings.Contains(text, frame.Dir) {
		t.Fatalf("%s text %q leaks the path of the files", where, text)
	}
}

func swapForALinkOutside(t *testing.T, path string) {
	t.Helper()
	outside := filepath.Join(t.TempDir(), "secret.png")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, path); err != nil {
		t.Fatal(err)
	}
}
