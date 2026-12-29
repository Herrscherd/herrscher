package turn

import (
	"testing"
	"testing/synctest"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
)

func gatewayMessage(id, text string) backlog.Item {
	item := message(text)
	item.MessageID = id
	return item
}

func TestAnAgentThatHangsUpAbandonsTheGatewayMessageWithItsID(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		fx.send(t, gatewayMessage("m-7", "hello"))
		fx.hangUp()
		abandoned := fx.shown(contracts.EventAbandoned)
		if len(abandoned) != 1 {
			t.Fatalf("abandoned events = %+v, want the turn once", abandoned)
		}
		if body := eventview.BodyAs[contracts.AbandonedEvent](abandoned[0].Body); body.MessageID != "m-7" {
			t.Fatalf("abandoned message ID = %q, want m-7", body.MessageID)
		}
	})
}

func TestTheHumanEventOfAGatewayMessageCarriesItsID(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		fx.send(t, gatewayMessage("m-8", "hello"))
		humans := fx.shown(contracts.EventHuman)
		if len(humans) != 1 {
			t.Fatalf("human events = %+v, want the message once", humans)
		}
		if body := eventview.BodyAs[contracts.HumanEvent](humans[0].Body); body.MessageID != "m-8" {
			t.Fatalf("human message ID = %q, want m-8", body.MessageID)
		}
	})
}

func TestAnEditedGatewayMessageKeepsItsIDAndItsNewText(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.send(t, gatewayMessage("m-10", "before"))
		if err := fx.backlog.Edit(fx.backlog.Waiting()[0].ID, "after"); err != nil {
			t.Fatalf("edit: %v", err)
		}
		fx.start(t)
		humans := fx.shown(contracts.EventHuman)
		if len(humans) != 1 {
			t.Fatalf("human events = %+v, want the message once", humans)
		}
		body := eventview.BodyAs[contracts.HumanEvent](humans[0].Body)
		if body.MessageID != "m-10" || body.Text != "after" {
			t.Fatalf("human event = message %q text %q, want m-10 with after", body.MessageID, body.Text)
		}
	})
}
