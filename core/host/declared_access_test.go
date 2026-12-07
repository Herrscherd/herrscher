package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestDeclaredAccessReadsAContributedVerbWithoutItsKind(t *testing.T) {
	path := []string{"chat", "channel", "post"}
	access := declaredAccess(path, true)
	if access == nil || access.Resource != contracts.ResourceConnection || access.Level != contracts.LevelSend {
		t.Fatalf("declaredAccess(%v, contributed) = %+v, want the connection send of channel post", path, access)
	}
	if declaredAccess(path, false) != nil {
		t.Fatal("a verb not contributed is looked up with its kind, which no declaration carries")
	}
	if declaredAccess([]string{"chat"}, true) != nil {
		t.Fatal("a kind alone names no verb")
	}
}
