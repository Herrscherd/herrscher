package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestDeclaredAccessReadsAContributedVerbWithoutItsKind(t *testing.T) {
	path := []string{"discord", "channel", "post"}
	access := declaredAccess(path, true)
	if access == nil || access.Resource != contracts.ResourceConnection || access.Level != contracts.LevelSend {
		t.Fatalf("declaredAccess(%v, contributed) = %+v, want the connection send of channel post", path, access)
	}
	if declaredAccess(path, false) != nil {
		t.Fatal("a verb not contributed is looked up with its kind, which no declaration carries")
	}
	if declaredAccess([]string{"discord"}, true) != nil {
		t.Fatal("a kind alone names no verb")
	}
}

func TestDeclaredLevelsGrantTheDeclaredLevelAndNothingWithoutADeclaration(t *testing.T) {
	if levels := declaredLevels(nil); levels != nil {
		t.Fatalf("declaredLevels(nil) = %v, want nothing granted", levels)
	}
	access := &contracts.Access{Resource: contracts.ResourceMailbox, Level: contracts.LevelDraft}
	if levels := declaredLevels(access); len(levels) != 1 || levels[0] != contracts.LevelDraft {
		t.Fatalf("declaredLevels = %v, want [draft]", levels)
	}
}
