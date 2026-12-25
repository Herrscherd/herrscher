//go:build !windows

package host

import (
	"context"
	"errors"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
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

func timesSaid(lines []string, want string) int {
	count := 0
	for _, line := range lines {
		if line == want {
			count++
		}
	}
	return count
}

var errPostRefused = errors.New("the platform refused the post")

func TestTheFifthRefusalOfATurnMessageWarnsTheOperatorOnceAtTheRestart(t *testing.T) {
	dir := t.TempDir()
	notePosts(t, dir, operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-undrawn"})
	operator := &operatorGateway{withdrawFails: 1 << 20}
	notices := operatorThrough(sessionOwning(operator))
	warnings := 0
	notices.bind(func(_ string, notice contracts.Notice) {
		if notice.Code == contracts.CodeOperatorPostUndrawn {
			warnings++
			if !slices.Contains(notice.Args, contracts.Text(noticeParamFamily, noticeRunFamily)) {
				t.Fatalf("warning args = %v, want the family %s", notice.Args, noticeRunFamily)
			}
		}
	})
	undrawn := undrawnLedgerNotice(notices, func() []string { return []string{"alpha"} })
	gateways := func() []Deps { return []Deps{{Gateway: operator}} }
	for range operatorpost.MaxLeftAttempts - 1 {
		hostOfFamily(noticeRunFamily, remindingFamily(operatorLedgerIn(dir), nil)).withdrawLeft(context.Background(), gateways, nil, undrawn)
	}
	if warnings != 0 {
		t.Fatalf("warnings before the fifth refusal = %d, want none", warnings)
	}
	hostOfFamily(noticeRunFamily, remindingFamily(operatorLedgerIn(dir), nil)).withdrawLeft(context.Background(), gateways, nil, undrawn)
	if warnings != 1 {
		t.Fatalf("warnings at the fifth refusal = %d, want exactly one", warnings)
	}
	hostOfFamily(noticeRunFamily, remindingFamily(operatorLedgerIn(dir), nil)).withdrawLeft(context.Background(), gateways, nil, undrawn)
	if warnings != 1 {
		t.Fatalf("warnings after the record was dropped = %d, want still one", warnings)
	}
}
