package host

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

type bindingGateway struct {
	kindGateway

	bound gateway.SessionControl
}

func (g *bindingGateway) BindSessionControl(control gateway.SessionControl) {
	g.bound = control
}

func TestGatewayReceivesTheAgentDirectoryThroughDegrade(t *testing.T) {
	store := agent.NewStore(t.TempDir())
	if _, err := store.Create(agent.CreateSpec{Name: "rin"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	h := newTestHub(t, func(needs *hubNeeds) {
		needs.voices = agent.NewDirectory(store, []string{"CHAT_BOT_TOKEN_RIN=secret-value"}, nil, nil)
	})
	chatGateway := &bindingGateway{kindGateway: kindGateway{kind: "chat"}}
	bindSessionControl([]Deps{{Gateway: gateway.Degrade(chatGateway)}}, h)

	directory, ok := chatGateway.bound.(gateway.AgentDirectory)
	if !ok {
		t.Fatalf("the control a gateway receives is %T, which is not an AgentDirectory", chatGateway.bound)
	}
	voices := directory.AgentVoices("chat")
	if len(voices) != 1 || voices[0].Agent != "rin" || voices[0].Token.Secret() != "secret-value" {
		t.Fatalf("voices = %+v; want rin with its token", voices)
	}
}
