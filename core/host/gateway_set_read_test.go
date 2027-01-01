package host

import (
	"bytes"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/gateway"
)

func TestAMessageWrittenWhileTheGatewayIsCutIsNotTakenWhenItIsSwitchedOnAgain(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, "m5")
	if err := st.ChangeGatewayEnabled(cursorKindA, false); err != nil {
		t.Fatal(err)
	}
	if err := st.ChangeGatewayEnabled(cursorKindA, true); err != nil {
		t.Fatal(err)
	}
	reader := newCursorReader(3, []gateway.Message{humanMessage("m6")}, []gateway.Message{humanMessage("m7")})
	driver := cursorDriver(st, &bytes.Buffer{})
	readSalon(t, driver, cursorKindA, reader)
	if got := queuedTexts(driver); !slices.Equal(got, []string{"m7"}) {
		t.Fatalf("after the switch back on the session took %v, want only m7: m6 was written while the gateway was cut", got)
	}
}
