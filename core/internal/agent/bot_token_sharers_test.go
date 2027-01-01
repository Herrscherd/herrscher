package agent

import (
	"slices"
	"testing"
)

func TestBotTokenSharersListsTheNamesOnTheSameKey(t *testing.T) {
	names := []string{"my_agent", "arbor", "my-agent", "other"}
	got := BotTokenSharers("chat", "my-agent", names)
	if want := []string{"my-agent", "my_agent"}; !slices.Equal(got, want) {
		t.Fatalf("sharers = %v, want %v", got, want)
	}
}

func TestBotTokenSharersIsAloneWithoutAClash(t *testing.T) {
	if got := BotTokenSharers("chat", "arbor", []string{"arbor", "rin"}); !slices.Equal(got, []string{"arbor"}) {
		t.Fatalf("sharers = %v, want the agent alone", got)
	}
}

func TestBotTokenSharersKeysOnTheGatewayKind(t *testing.T) {
	if got := BotTokenSharers("relay", "arbor", []string{"arbor", "arbor"}); len(got) != 2 {
		t.Fatalf("sharers = %v, want both names on relay", got)
	}
	if got := BotTokenSharers("chat", "arbor", []string{"arbor"}); BotTokenKey("chat", "arbor") == BotTokenKey("relay", "arbor") || len(got) != 1 {
		t.Fatalf("a key must depend on the gateway kind: %v", got)
	}
}
