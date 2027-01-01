package agent

import (
	"slices"
	"testing"
)

func TestBotTokenSharersListsTheNamesOnTheSameKey(t *testing.T) {
	names := []string{"my_agent", "arbor", "my-agent", "other"}
	got := BotTokenSharers("discord", "my-agent", names)
	if want := []string{"my-agent", "my_agent"}; !slices.Equal(got, want) {
		t.Fatalf("sharers = %v, want %v", got, want)
	}
}

func TestBotTokenSharersIsAloneWithoutAClash(t *testing.T) {
	if got := BotTokenSharers("discord", "arbor", []string{"arbor", "rin"}); !slices.Equal(got, []string{"arbor"}) {
		t.Fatalf("sharers = %v, want the agent alone", got)
	}
}

func TestBotTokenSharersKeysOnTheGatewayKind(t *testing.T) {
	if got := BotTokenSharers("telegram", "arbor", []string{"arbor", "arbor"}); len(got) != 2 {
		t.Fatalf("sharers = %v, want both names on telegram", got)
	}
	if got := BotTokenSharers("discord", "arbor", []string{"arbor"}); BotTokenKey("discord", "arbor") == BotTokenKey("telegram", "arbor") || len(got) != 1 {
		t.Fatalf("a key must depend on the gateway kind: %v", got)
	}
}
