package host

import (
	"context"
	"io"
	"reflect"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestTokenCeilingEventCarriesTheCodeAndItsFigures(t *testing.T) {
	driver := newSessionDriver(newHostMessages(), clitext.NewMessages(), "alpha", []contracts.GatewaySet{}, nil, nil, io.Discard)
	var bus []contracts.Event
	driver.emitTap = func(event contracts.Event) { bus = append(bus, event) }

	driver.enforceTokenGuard(context.Background(), &tokenGuard{headroom: 20, capped: true}, contracts.Event{TokensIn: 80})

	if len(bus) != 1 {
		t.Fatalf("the bus carries %d events, want the ceiling notice alone", len(bus))
	}
	want := contracts.Notice{Code: contracts.CodeTurnTokenCeiling, Args: []contracts.Arg{
		contracts.Text("Spent", "80"),
		contracts.Text("Margin", "20"),
	}}
	if bus[0].T != eventwire.EventStatus || bus[0].Text != "" {
		t.Fatalf("ceiling event = %+v, want a status event that carries the code and no text", bus[0])
	}
	if got := *bus[0].Notice; !reflect.DeepEqual(got, want) {
		t.Fatalf("ceiling notice = %+v, want %+v", got, want)
	}
}
