package voice

import (
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
)

func cutMessagesOn(surface string) noticeroute.Policy {
	return noticeroute.Policy{}.WithPlace(noticeroute.Place{Surface: surface, Project: testProject}, []noticeroute.PlaceSetting{{Stream: noticeroute.StreamMessages}})
}

func TestTheFilesOfAReplyStayOutOfASalonThatCutsMessages(t *testing.T) {
	root := t.TempDir()
	chatGateway := newFileScreen()
	voice := voiceIn(t, setting{gateways: []gateway.Gateway{chatGateway}, root: root, routes: cutMessagesOn("banyan")})

	voice.Reply(t.Context(), lastReply(), frameWithPicture(t, root))

	if len(chatGateway.calls) != 0 {
		t.Fatalf("the cut salon got %q, want neither the reply nor its files", chatGateway.calls)
	}
}

func TestTheFilesOfAReplyReachTheSalonThatAnsweredIt(t *testing.T) {
	root := t.TempDir()
	chatGateway := newFileScreen()
	voice := voiceIn(t, setting{gateways: []gateway.Gateway{chatGateway}, root: root, routes: cutMessagesOn("banyan")})
	voice.Answer(contracts.Conversation{Gateway: "banyan"})

	voice.Reply(t.Context(), lastReply(), frameWithPicture(t, root))

	if !slices.Contains(chatGateway.calls, "send") || !slices.Equal(chatGateway.names, []string{"a.png"}) {
		t.Fatalf("calls %q, names %q, want the picture sent to the salon that asked", chatGateway.calls, chatGateway.names)
	}
}
