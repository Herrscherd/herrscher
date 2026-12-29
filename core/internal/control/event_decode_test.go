package control

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestScanEventsSkipsAWrongJSONTypeOfAnEventField(t *testing.T) {
	var handled []contracts.Event
	err := ScanEvents(strings.NewReader(`{"t":"chunk","tokens":"12"}`+"\n"+`{"t":"chunk","text":"next","tokens":12}`+"\n"), func(event contracts.Event) error {
		handled = append(handled, event)
		return nil
	})
	if err != nil {
		t.Fatalf("ScanEvents = %v, want the refused line skipped and the link kept", err)
	}
	if len(handled) != 1 || eventview.BodyAs[contracts.ChunkEvent](handled[0].Body).Text != "next" {
		t.Fatalf("handled %v, want only the well-formed line after the refused one", handled)
	}
}

func TestScanEventsKeepsAWellFormedEvent(t *testing.T) {
	var got contracts.Event
	err := ScanEvents(strings.NewReader(`{"t":"chunk","text":"hi","tokens":12}`+"\n"), func(event contracts.Event) error {
		got = event
		return nil
	})
	if err != nil {
		t.Fatalf("ScanEvents: %v", err)
	}
	if eventview.Of(got).Text != "hi" || eventview.Of(got).Tokens != 12 {
		t.Fatalf("event = %+v, want text hi and tokens 12", got)
	}
}
