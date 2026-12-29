//go:build !windows

package host

import (
	"context"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
)

func abandonedWaitKey() string {
	return noticeTrace(contracts.Notice{Code: contracts.CodeTurnInterrupted})
}

func turnInterrupted(id string) operatorpost.Wait {
	return operatorpost.Wait{ID: id, Lang: i18n.English, Code: contracts.CodeTurnInterrupted}
}

type namedGateway struct {
	plainGateway

	kind string
}

func (g *namedGateway) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: g.kind}
}

func TestTheFifthRefusalOfATurnMessageWarnsTheOperatorOnceAtTheRestart(t *testing.T) {
	dir := t.TempDir()
	notePosts(t, dir, operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-undrawn"})
	operator := &operatorGateway{withdrawFails: 1 << 20}
	table := sessionOwning(operator)
	warnings := 0
	table.notices = noticesHeard(func(notice contracts.Notice) {
		if notice.Code == contracts.CodeOperatorPostUndrawn {
			warnings++
			if !slices.Contains(notice.Args, contracts.Text("Family", noticeRunFamily)) {
				t.Fatalf("warning args = %v, want the family %s", notice.Args, noticeRunFamily)
			}
		}
	})
	restart := func() {
		familiesOf(remindingFamily(t, operatorLedgerIn(dir), operatorThrough(table))).WithdrawLeft(context.Background(), func() []gateway.Gateway { return []gateway.Gateway{operator} })
	}
	for range operatorpost.MaxLeftAttempts - 1 {
		restart()
	}
	if warnings != 0 {
		t.Fatalf("warnings before the fifth refusal = %d, want none", warnings)
	}
	restart()
	if warnings != 1 {
		t.Fatalf("warnings at the fifth refusal = %d, want exactly one", warnings)
	}
	restart()
	if warnings != 1 {
		t.Fatalf("warnings after the record was dropped = %d, want still one", warnings)
	}
}
