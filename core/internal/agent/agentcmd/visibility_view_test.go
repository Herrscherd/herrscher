package agentcmd

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func TestViewOfAgentShowsItsVisibility(t *testing.T) {
	org, err := agent.ParseVisibility("org:vsk")
	if err != nil {
		t.Fatal(err)
	}
	if got := viewOfAgent(&agent.Agent{Name: "scripter", Visibility: org}, false).Visibility; got != "org:vsk" {
		t.Fatalf("visibility = %q, want org:vsk", got)
	}
	if got := viewOfAgent(&agent.Agent{Name: "scripter"}, false).Visibility; got != "everyone" {
		t.Fatalf("default visibility = %q, want everyone", got)
	}
	unreadable := &agent.Agent{Name: "scripter", Visibility: agent.VisibilityEveryone(), VisibilityErr: errors.New("unreadable")}
	if got := viewOfAgent(unreadable, false).Visibility; got != "owner" {
		t.Fatalf("unreadable visibility = %q, want owner", got)
	}
}

func TestVisibilityIsInTheJSONOfAgentListAndShow(t *testing.T) {
	encoded, err := json.Marshal(viewOfAgent(&agent.Agent{Name: "scripter"}, false))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"visibility":"everyone"`) {
		t.Fatalf("JSON = %s, want a visibility field", encoded)
	}
}
