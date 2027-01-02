package agentcmd_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

const (
	repoOfOldAgent = "forge.example.test/o/a"
	repoOfOther    = "forge.example.test/o/b"
)

func deskWithTriggers(t *testing.T) *desk {
	t.Helper()
	opened := deskWithRin(t)
	opened.triggers = map[string]string{repoOfOldAgent: rin, repoOfOther: "other"}
	return opened
}

func TestAgentRenameNamesOnlyTheReposWhoseTriggerStillNamesTheOldAgent(t *testing.T) {
	text := deskWithTriggers(t).must(t, "agent", "rename", "--name", rin, "--new-name", "ren")

	if !strings.Contains(text, repoOfOldAgent) {
		t.Fatalf("reply = %q, want the repository whose trigger names rin", text)
	}
	if strings.Contains(text, repoOfOther) {
		t.Fatalf("reply = %q, must not name the repository of another agent", text)
	}
}

func TestAgentRenameNamesTheTriggersInFrench(t *testing.T) {
	opened := deskWithTriggers(t)
	opened.lang = i18n.French

	text := opened.must(t, "agent", "rename", "--name", rin, "--new-name", "ren")
	if !strings.Contains(text, repoOfOldAgent) || !strings.Contains(text, "déclencheur d'issue") {
		t.Fatalf("reply = %q, want the French trigger line for %s", text, repoOfOldAgent)
	}
}

func TestAgentRenameJSONListsTheStaleTriggers(t *testing.T) {
	text := deskWithTriggers(t).must(t, "agent", "rename", "--name", rin, "--new-name", "ren", "--json")

	var reply struct {
		Name     string `json:"name"`
		NewName  string `json:"new_name"`
		Triggers []struct {
			Repo     string `json:"repo"`
			Agent    string `json:"agent"`
			NewAgent string `json:"new_agent"`
		} `json:"stale_triggers"`
	}
	if err := json.Unmarshal([]byte(text), &reply); err != nil {
		t.Fatalf("reply %q is not JSON: %v", text, err)
	}
	if reply.Name != rin || reply.NewName != "ren" {
		t.Fatalf("reply = %+v, want rin renamed to ren", reply)
	}
	if len(reply.Triggers) != 1 || reply.Triggers[0].Repo != repoOfOldAgent || reply.Triggers[0].Agent != rin || reply.Triggers[0].NewAgent != "ren" {
		t.Fatalf("stale triggers = %+v, want only %s", reply.Triggers, repoOfOldAgent)
	}
}
